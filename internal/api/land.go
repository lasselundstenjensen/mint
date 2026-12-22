package api

import (
	"context"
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
// commit conflicts, the patch changed or a pre-land check fails.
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
	if b, err := s.repo.CurrentBranch(ctx); err == nil && b == p.TargetBranch {
		return nil, fmt.Errorf("%w: %s is checked out here; switch to another branch to land into it", core.ErrRule, b)
	}
	unlock, err := s.repo.Lock(ctx, p.TargetBranch, "land "+p.ID, staleLock)
	if err != nil {
		return nil, err
	}
	defer unlock(ctx)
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
	strategy := core.StrategyRebase
	if in.Squash {
		strategy = core.StrategySquash
	}
	commits, err := s.rebuild(ctx, p, tip, strategy)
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
	id, err := core.NewID(s.now())
	if err != nil {
		return nil, err
	}
	rec, err := p.Land(id, s.now(), who, core.Landing{Strategy: strategy, From: tip, To: to, Commits: commits, Checks: checks})
	if err != nil {
		return nil, err
	}
	if err := s.append(ctx, core.KindPR, p.ID, rec); err != nil {
		return nil, err
	}
	zerolog.Ctx(ctx).Info().Str("pr", p.ID).Str("target", p.TargetBranch).Str("strategy", string(strategy)).
		Int("commits", len(commits)).Msg("PR landed")
	return s.closeIssues(ctx, p, in.AgentName)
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
			return nil, patchChanged(p)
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
		return nil, patchChanged(p)
	}
	return commits, nil
}

func patchChanged(p *core.PR) error {
	return fmt.Errorf("%w: rebasing PR %s onto %s changed its patch; update the source branch and review it again",
		core.ErrRule, p.ID, p.TargetBranch)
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
