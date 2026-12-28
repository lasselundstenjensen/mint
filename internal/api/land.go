package api

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rs/zerolog"

	"github.com/lasselundstenjensen/mint/internal/core"
)

// mint commits every landed commit (R-MRG-09).
var mintCommitter = core.Actor{Name: "mint", Email: "mint@agents.mint.invalid", Kind: core.Agent}

// staleLock is how old a landing lock must be before another lander breaks it.
const staleLock = 10 * time.Minute

// Land lands an approved PR on its target branch (ADR 0006), under the
// target's landing lock:
//
//	1 ready?      approved, no open escalations, required checks passed
//	2 rebase      each commit onto the target tip, with trailers
//	   or squash  one commit: PR title and description, with trailers
//	3 same patch? patch-ids of the result equal the reviewed revision's
//	4 checks      the target policy's pre-land checks, run on the result
//	5 move        fast-forward the target (compare-and-swap)
//	6 record      pr.landed, then close the issues the PR closes
//
// It refuses, leaving the target untouched, when the PR is not ready, a
// commit conflicts, the patch changed (the rebased result then becomes the
// next revision, to review again) or a pre-land check fails.
func (s *Service) Land(ctx context.Context, in LandInput) (*PR, error) {
	full, err := s.resolveID(ctx, in.PR)
	if err != nil {
		return nil, err
	}
	who, err := s.actor(ctx, in.AgentName)
	if err != nil {
		return nil, err
	}
	p, err := s.load(ctx, full)
	if err != nil {
		return nil, err
	}
	// Moving the checked-out branch would leave the working tree showing
	// the landed changes reversed; landing never touches the working tree.
	if err := s.notCheckedOut(ctx, p.TargetBranch); err != nil {
		return nil, err
	}
	unlock, err := s.repo.Lock(ctx, p.TargetBranch, "land "+p.ID, staleLock)
	if err != nil {
		return nil, err
	}
	defer unlock(context.WithoutCancel(ctx))    // also when stopped halfway, or the next landing waits for staleLock
	if p, err = s.load(ctx, full); err != nil { // as it is now that we hold the lock
		return nil, err
	}
	if err := p.ReadyToLand(); err != nil {
		return nil, err
	}
	tip, err := s.repo.Resolve(ctx, p.TargetBranch)
	if err != nil {
		return nil, err
	}
	cut, err := s.cutShort(ctx, p, tip)
	if err != nil {
		return nil, err
	}
	if cut != nil {
		return s.recordLanding(ctx, p, who, *cut, in.AgentName)
	}
	strategy := core.StrategyRebase
	if in.Squash {
		strategy = core.StrategySquash
	}
	commits, err := s.rebuild(ctx, p, tip, strategy)
	if errors.Is(err, errPatchChanged) {
		return nil, s.reviseRebased(ctx, p, tip, who)
	}
	if err != nil {
		return nil, err
	}
	to := commits[len(commits)-1]
	pol, err := s.policyAt(ctx, p.TargetBranch)
	if err != nil {
		return nil, err
	}
	checks, err := s.runPreLandChecks(ctx, pol.PreLandChecks, to)
	if err != nil {
		return nil, err
	}
	if err := s.repo.UpdateBranch(ctx, p.TargetBranch, to, tip); err != nil {
		return nil, err
	}
	return s.recordLanding(ctx, p, who, core.Landing{Strategy: strategy, From: tip, To: to, Commits: commits, Checks: checks}, in.AgentName)
}

// notCheckedOut refuses to move a branch that some worktree has checked out.
func (s *Service) notCheckedOut(ctx context.Context, branch string) error {
	dir, err := s.repo.CheckedOutIn(ctx, branch)
	if err == nil && dir != "" {
		err = fmt.Errorf("%w: %s is checked out in %s: switch to another branch there, then try again", core.ErrRule, branch, dir)
	}
	return err
}

// recordLanding writes the landing record and closes the issues.
func (s *Service) recordLanding(ctx context.Context, p *core.PR, who core.Actor, l core.Landing, agent string) (*PR, error) {
	id, err := core.NewID(s.now())
	if err != nil {
		return nil, err
	}
	rec, err := p.Land(id, s.now(), who, l)
	if err != nil {
		return nil, err
	}
	if err := s.append(ctx, core.KindPR, p.ID, rec); err != nil {
		return nil, err
	}
	zerolog.Ctx(ctx).Info().Str("pr", p.ID).Str("target", p.TargetBranch).Str("strategy", string(l.Strategy)).
		Int("commits", len(l.Commits)).Msg("PR landed")
	return s.closeIssues(ctx, p, agent)
}

// cutShort finds a landing of the PR's current revision that moved the
// target but was stopped before it was recorded; nil if there is none.
//
//	revision base ── ... ── from ── c1' ── c2' ── ... ── tip
//	                                └ mint's commits with this PR's trailers
func (s *Service) cutShort(ctx context.Context, p *core.PR, tip string) (*core.Landing, error) {
	cur := p.Current()
	log, err := s.repo.Log(ctx, cur.Base, tip)
	if err != nil {
		return nil, err
	}
	var commits []string
	for _, c := range log {
		if t := core.ParseTrailers(c.Message); c.Committer == mintCommitter.Email && t.PR == p.ID && t.Revision == cur.Head {
			commits = append(commits, c.SHA)
		}
	}
	if len(commits) == 0 {
		return nil, nil
	}
	from, err := s.repo.Resolve(ctx, commits[0]+"^")
	if err != nil {
		return nil, err
	}
	pol, err := s.policyAt(ctx, p.TargetBranch)
	if err != nil {
		return nil, err
	}
	l := core.Landing{Strategy: core.StrategyRebase, From: from, To: commits[len(commits)-1], Commits: commits}
	for _, c := range pol.PreLandChecks {
		l.Checks = append(l.Checks, c.Name) // the target moves only after they pass
	}
	// Trailers can be copied; the patch shows whether this is the PR.
	for _, l.Strategy = range []core.Strategy{core.StrategyRebase, core.StrategySquash} {
		if same, err := s.samePatch(ctx, cur, l); err != nil {
			return nil, err
		} else if same {
			zerolog.Ctx(ctx).Info().Str("pr", p.ID).Str("target", p.TargetBranch).Msg("recording a landing that was cut short")
			return &l, nil
		}
	}
	return nil, fmt.Errorf("%w: %s has commits that name PR %s but carry another patch than its revision %d; find out where they came from before landing",
		core.ErrRule, p.TargetBranch, p.ID, cur.Number)
}

// rebuild writes the PR's current revision onto tip with trailers and
// checks that the result carries the reviewed patch (R-MRG-02, R-MRG-06).
func (s *Service) rebuild(ctx context.Context, p *core.PR, tip string, strategy core.Strategy) ([]string, error) {
	cur := p.Current()
	tr := core.TrailersFor(p, "")
	if strategy == core.StrategySquash {
		c, err := s.repo.Squash(ctx, core.Squash{Base: cur.Base, Head: cur.Head, Onto: tip, Author: p.Author,
			Committer: mintCommitter, Message: tr.AddTo(p.Title + "\n\n" + p.Description)})
		if err != nil {
			return nil, err
		}
		reviewed, err := s.repo.CombinedPatchID(ctx, cur.Base, cur.Head)
		if err != nil {
			return nil, err
		}
		landed, err := s.repo.CombinedPatchID(ctx, tip, c)
		if err != nil {
			return nil, err
		}
		if reviewed != landed {
			return nil, errPatchChanged
		}
		return []string{c}, nil
	}
	commits, err := s.repo.Rebase(ctx, core.Rebase{Base: cur.Base, Head: cur.Head, Onto: tip, Committer: mintCommitter, Message: tr.AddTo})
	if err != nil {
		return nil, err
	}
	reviewed, err := s.repo.PatchIDs(ctx, cur.Base, cur.Head)
	if err != nil {
		return nil, err
	}
	landed, err := s.repo.PatchIDs(ctx, tip, commits[len(commits)-1])
	if err != nil {
		return nil, err
	}
	if !core.PatchEquivalent(reviewed, landed) {
		return nil, errPatchChanged
	}
	return commits, nil
}

// errPatchChanged is rebuild's answer when the result's patch is not the
// reviewed one.
var errPatchChanged = errors.New("patch changed")

// reviseRebased turns a rebase that changed the patch into the PR's next
// revision (R-MRG-06): the commits rebased onto tip, without trailers,
// kept on a mint ref so the author's branch stays as it is. The new
// revision needs approving again, so it refuses the landing.
//
//	before   revision n:   base ── c1 ── c2          (approved)
//	after    revision n+1: tip ── c1' ── c2'         refs/mint/rebased/<PR>/<n+1>
func (s *Service) reviseRebased(ctx context.Context, p *core.PR, tip string, who core.Actor) error {
	cur := p.Current()
	commits, err := s.repo.Rebase(ctx, core.Rebase{Base: cur.Base, Head: cur.Head, Onto: tip, Committer: mintCommitter,
		Message: func(m string) string { return m }})
	if err != nil {
		return err
	}
	head := commits[len(commits)-1]
	ref, err := s.repo.KeepRebased(ctx, p.ID, cur.Number+1, head)
	if err != nil {
		return err
	}
	id, err := core.NewID(s.now())
	if err != nil {
		return err
	}
	rec, err := p.ReviseRebased(id, s.now(), who, tip, head, ref)
	if err != nil {
		return err
	}
	if err := s.append(ctx, core.KindPR, p.ID, rec); err != nil {
		return err
	}
	zerolog.Ctx(ctx).Info().Str("pr", p.ID).Str("ref", ref).Int("revision", cur.Number+1).Msg("rebase changed the patch; new revision")
	return fmt.Errorf("%w: rebasing PR %s onto %s changed its patch, so the rebased result is now revision %d (%s); review it again, then land",
		core.ErrRule, p.ID, p.TargetBranch, cur.Number+1, ref)
}

// closeIssues closes the open issues the PR's description closes
// (R-ISS-03) and returns the landed PR.
func (s *Service) closeIssues(ctx context.Context, p *core.PR, agent string) (*PR, error) {
	out, err := s.GetPR(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	for _, issue := range out.Closes {
		is, err := s.GetIssue(ctx, issue)
		if err != nil {
			return nil, err
		}
		if is.State == string(core.IssueClosed) {
			continue
		}
		if _, err := s.SetIssueState(ctx, issue, string(core.IssueClosed), agent); err != nil {
			return nil, err
		}
	}
	return out, nil
}
