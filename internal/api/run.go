package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"github.com/lasselundstenjensen/mint/internal/config"
	"github.com/lasselundstenjensen/mint/internal/core"
)

// SelectIssues picks the issues a run of the factory works on (R-FAC-01):
// the named ones in the order given, whatever their labels, or without
// names every open issue labelled factory, oldest first. An unknown or
// closed issue refuses the whole selection.
func (s *Service) SelectIssues(ctx context.Context, names []string) ([]IssueSummary, error) {
	if len(names) == 0 {
		return s.ListIssues(ctx, IssueFilter{State: string(core.IssueOpen), Label: config.FactoryLabel})
	}
	var selected []IssueSummary
	var refused []error
	for _, name := range names {
		is, err := s.loadIssue(ctx, name)
		switch {
		case err != nil:
			refused = append(refused, err)
		case is.State != core.IssueOpen:
			refused = append(refused, fmt.Errorf("%w: issue %s is closed: reopen it first", ErrRule, ShortID(is.ID)))
		case !slices.ContainsFunc(selected, func(o IssueSummary) bool { return o.ID == is.ID }):
			selected = append(selected, issueSummary(is))
		}
	}
	if len(refused) > 0 {
		return nil, errors.Join(refused...)
	}
	return selected, nil
}

// Agents do the work of a run that needs thought. The factory gives each
// task its own copy of the code, records the result and decides what comes
// next; agents never touch branches or records themselves (R-AGT-02).
type Agents interface {
	// Author solves the issue with commits in task.Dir and returns the text
	// of the PR, or asks what it needs to know first.
	Author(ctx context.Context, task AgentTask) (Authored, error)
	// Review looks at the PR's current revision and returns a review. The
	// factory fills in the PR, the revision and the reviewer.
	Review(ctx context.Context, task AgentTask) (ReviewInput, error)
	// Fix answers the requested changes with commits in task.Dir, and with
	// replies to line comments. The factory fills in the PR and the agent.
	// With task.Conflict it moves the PR's commits onto the target instead.
	Fix(ctx context.Context, task AgentTask) (Fixed, error)
}

// Fixed is what the fixer answers besides its commits.
type Fixed struct {
	Replies  []ThreadInput
	Question string // what a human has to decide before the conflict can be resolved
}

// AgentTask is what an agent gets to work with.
type AgentTask struct {
	Issue *Issue
	PR    *PR    // nil for the author
	Dir   string // a temporary checkout: the target branch for the author, else the PR's current revision
	// Conflict, if set, says why the PR cannot land. Dir is then the target
	// branch, and Fix has to add the PR's commits to it, one for one.
	Conflict string
	setup    agentSetup
}

// How an issue came out of a run.
const (
	OutcomeDone    = "done"    // landed, or nothing was left to do
	OutcomeWaiting = "waiting" // a human has to act
	OutcomeFailed  = "failed"  // something broke; run again to retry
)

// RunResult says how one issue came out of a run.
type RunResult struct {
	Issue   string `json:"issue"`
	Title   string `json:"title"`
	PR      string `json:"pr"`      // empty when none is open
	Outcome string `json:"outcome"` // done, waiting or failed
	Why     string `json:"why"`     // for waiting and failed
}

const (
	// maxFixes is how often a run lets the fixer try on one issue before it
	// asks a human, so that agents that disagree do not go on forever.
	maxFixes = 10
	// runSyncTimeout is the longest a run waits for the remote per sync.
	runSyncTimeout = 30 * time.Second
	// runTarget is the branch that a run's PRs land on.
	runTarget = "main"
)

// Run takes the selected issues (see SelectIssues) through author, review,
// fix and landing, one issue at a time (R-FAC-02):
//
//	sync, select ──► issue 1 ──► issue 2 ──► ... ──► results
//	                   │ next step ──► take it ──► sync ─┐
//	                   └──────────◄──────────────────────┘
//	                   until it is done, waits for a human, or fails
//
// Only one run at a time works in a clone. An issue that waits or fails
// does not stop the others. Run ends early only when ctx does; what was
// finished is recorded, and another run goes on from there (R-FAC-03).
func (s *Service) Run(ctx context.Context, names []string, agents Agents) ([]RunResult, error) {
	end, err := s.startRun(ctx)
	if err != nil {
		return nil, err
	}
	defer end()
	s.syncInRun(ctx)
	issues, err := s.SelectIssues(ctx, names)
	if err != nil {
		return nil, err
	}
	results := []RunResult{}
	for _, is := range issues {
		s.workingOn(ctx, is.ID)
		r := s.runIssue(ctx, is.ID, agents)
		if ctx.Err() != nil {
			return results, ctx.Err()
		}
		r.Issue, r.Title = is.ID, is.Title
		zerolog.Ctx(ctx).Info().Str("issue", r.Issue).Str("pr", r.PR).Str("outcome", r.Outcome).Str("why", r.Why).Msg("issue left the factory")
		results = append(results, r)
	}
	return results, nil
}

// startRun refuses a second run in the same clone: both could open a
// PR for the same issue. It returns the function that ends the run.
func (s *Service) startRun(ctx context.Context) (func() error, error) {
	locker, ok := s.store.(core.RunLocker)
	if !ok {
		return func() error { return nil }, nil
	}
	end, err := locker.StartRun(ctx)
	if !errors.Is(err, core.ErrRunning) {
		return end, err
	}
	on := ""
	if _, issue, err := locker.Running(ctx); err == nil && issue != "" {
		on = ", working on issue " + ShortID(issue)
	}
	return nil, fmt.Errorf("%w: %w here%s: wait for it to finish, or stop it and use mint run again", ErrRule, core.ErrRunning, on)
}

// workingOn notes the issue for mint status. The run does not depend on it.
func (s *Service) workingOn(ctx context.Context, issue string) {
	if locker, ok := s.store.(core.RunLocker); ok {
		if err := locker.WorkingOn(ctx, issue); err != nil {
			zerolog.Ctx(ctx).Warn().Err(err).Msg("mint status cannot show what the run works on")
		}
	}
}

func (s *Service) syncInRun(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, runSyncTimeout)
	defer cancel()
	s.AutoSync(ctx)
}

// runIssue takes steps for one issue until none is left for the factory.
func (s *Service) runIssue(ctx context.Context, issue string, agents Agents) RunResult {
	for fixes := 0; ; {
		step, err := s.nextStep(ctx, issue)
		if err != nil {
			return RunResult{Outcome: OutcomeFailed, Why: err.Error()}
		}
		switch step.Kind {
		case core.StepDone:
			if err := s.finishLanding(ctx, step.PR); err != nil {
				return RunResult{Outcome: OutcomeFailed, PR: step.PR, Why: err.Error()}
			}
			return RunResult{Outcome: OutcomeDone, PR: step.PR}
		case core.StepWait:
			return RunResult{Outcome: OutcomeWaiting, PR: step.PR, Why: step.Why}
		case core.StepFix:
			if fixes++; fixes > maxFixes {
				return RunResult{Outcome: OutcomeWaiting, PR: step.PR, Why: fmt.Sprintf("changes are still requested after %d fixes", maxFixes)}
			}
		}
		zerolog.Ctx(ctx).Info().Str("issue", issue).Str("pr", step.PR).Str("step", string(step.Kind)).Msg("factory step")
		err = s.takeStep(ctx, issue, step, agents)
		s.syncInRun(ctx)
		if err == nil {
			continue
		}
		zerolog.Ctx(ctx).Warn().Str("issue", issue).Str("pr", step.PR).Str("step", string(step.Kind)).Err(err).Msg("factory step failed")
		// A refused landing can leave a new revision to review (R-MRG-06).
		if next, nerr := s.nextStep(ctx, issue); step.Kind == core.StepLand && nerr == nil && next.Kind != core.StepLand {
			continue
		}
		out := RunResult{Outcome: OutcomeFailed, PR: step.PR, Why: err.Error()}
		if errors.Is(err, ErrRule) || errors.Is(err, ErrConflict) {
			out.Outcome = OutcomeWaiting
		}
		return out
	}
}

// finishLanding closes the issues of a landed PR, in case an earlier run
// was stopped before it did.
func (s *Service) finishLanding(ctx context.Context, pr string) error {
	if pr == "" {
		return nil // the issue was closed without a PR
	}
	p, err := s.load(ctx, pr)
	if err == nil {
		_, err = s.closeIssues(ctx, p, "mint")
	}
	return err
}

// nextStep loads an issue and its PRs and decides what comes next.
func (s *Service) nextStep(ctx context.Context, issue string) (core.Step, error) {
	is, err := s.loadIssue(ctx, issue)
	if err != nil {
		return core.Step{}, err
	}
	var prs []*core.PR
	for _, id := range is.Links {
		p, err := s.load(ctx, id)
		if err != nil {
			return core.Step{}, err
		}
		prs = append(prs, p)
	}
	step := core.NextStep(is, prs)
	if step.Kind != core.StepAuthor {
		return step, nil
	}
	// A run that was stopped can leave a PR that is not linked yet.
	pr, err := s.unlinkedPR(ctx, is)
	if err != nil || pr == nil {
		return step, err
	}
	if _, err := s.LinkIssue(ctx, issue, pr.ID, pr.Author.Name); err != nil {
		return step, err
	}
	return core.NextStep(is, append(prs, pr)), nil
}

// unlinkedPR finds an open PR by an agent that closes the issue
// but is not linked to it; nil if there is none.
func (s *Service) unlinkedPR(ctx context.Context, is *core.Issue) (*core.PR, error) {
	open, err := s.ListPRs(ctx, "")
	if err != nil {
		return nil, err
	}
	for _, sum := range open {
		if sum.Author.Kind != string(core.Agent) || slices.Contains(is.Links, sum.ID) {
			continue
		}
		p, err := s.load(ctx, sum.ID)
		if err != nil {
			return nil, err
		}
		if !p.Terminal() && slices.Contains(core.ClosingRefs(p.Description), is.ID) {
			return p, nil
		}
	}
	return nil, nil
}

func (s *Service) takeStep(ctx context.Context, issue string, step core.Step, agents Agents) error {
	if step.Kind == core.StepLand {
		_, err := s.Land(ctx, LandInput{PR: step.PR, AgentName: "mint"})
		if errors.Is(err, core.ErrNotApplicable) {
			return s.resolveConflict(ctx, issue, step.PR, err, agents)
		}
		return err
	}
	is, err := s.GetIssue(ctx, issue)
	if err != nil {
		return err
	}
	if step.Kind == core.StepAuthor {
		return s.author(ctx, is, agents)
	}
	pr, err := s.GetPR(ctx, step.PR)
	if err != nil {
		return err
	}
	if step.Kind == core.StepFix {
		return s.fix(ctx, is, pr, agents)
	}
	return s.review(ctx, is, pr, agents)
}

// author has the author agent solve the issue and opens the PR. If the
// agent asks a question instead, it becomes a comment on the issue.
func (s *Service) author(ctx context.Context, is *Issue, agents Agents) error {
	setup, err := s.agentWithRole(ctx, runTarget, "author")
	if err != nil {
		return err
	}
	if ctx, err = s.startAgent(ctx, setup, is.ID); err != nil {
		return err
	}
	tip, err := s.repo.Resolve(ctx, runTarget)
	if err != nil {
		return err
	}
	var got Authored
	head, err := s.inClone(ctx, setup.Name, tip, func(dir string) (err error) {
		got, err = agents.Author(ctx, AgentTask{Issue: is, Dir: dir, setup: setup})
		return err
	})
	if err != nil {
		return seeLog(ctx, setup, err)
	}
	if got.Question != "" {
		_, err := s.CommentIssue(ctx, is.ID, got.Question, setup.Name)
		return seeLog(ctx, setup, err)
	}
	if head == tip {
		return fmt.Errorf("%w: the author agent made no commits", ErrRule)
	}
	// A name of its own for each attempt: an earlier PR keeps its branch.
	branch := "mint/issue-" + strings.ToLower(ShortID(is.ID))
	for n, name := 2, branch; ; n++ {
		if _, err := s.repo.Resolve(ctx, "refs/heads/"+branch); err != nil {
			break
		}
		branch = fmt.Sprintf("%s-%d", name, n)
	}
	if err := s.repo.UpdateBranch(ctx, branch, head, strings.Repeat("0", len(head))); err != nil {
		return err
	}
	closes, err := s.closedIssues(ctx, got.Description)
	if err != nil {
		return err
	}
	if !slices.Contains(closes, is.ID) {
		got.Description = strings.TrimSpace(got.Description + "\n\nCloses " + is.ID)
	}
	_, err = s.OpenPR(ctx, OpenPRInput{Title: got.Title, Description: got.Description, SourceBranch: branch, TargetBranch: runTarget, AgentName: setup.Name})
	return seeLog(ctx, setup, err)
}

// review has the reviewer agent review the PR's current revision.
func (s *Service) review(ctx context.Context, is *Issue, pr *PR, agents Agents) error {
	setup, err := s.agentWithRole(ctx, pr.TargetBranch, "reviewer")
	if err != nil {
		return err
	}
	if ctx, err = s.startAgent(ctx, setup, is.ID); err != nil {
		return err
	}
	var in ReviewInput
	if _, err := s.inClone(ctx, setup.Name, pr.Revisions[len(pr.Revisions)-1].Head, func(dir string) (err error) {
		in, err = agents.Review(ctx, AgentTask{Issue: is, PR: pr, Dir: dir, setup: setup})
		return seeLog(ctx, setup, err)
	}); err != nil {
		return err
	}
	in.PR, in.Revision, in.AgentName = pr.ID, pr.Revision, setup.Name
	_, err = s.SubmitReview(ctx, in)
	return seeLog(ctx, setup, err)
}

// seeLog adds to an agent's error where the log of its run is. The error is
// then no longer a broken rule that waits for a human: another run of the
// agent may do better.
func seeLog(ctx context.Context, a agentSetup, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %v (log: .git/mint/runs/%s.json)", a.Name, err, agentRun(ctx).ID)
}

// fix has the fixer agent answer the requested changes, records its
// commits as the PR's next revision and posts its replies.
func (s *Service) fix(ctx context.Context, is *Issue, pr *PR, agents Agents) error {
	// Someone who has the PR's branch open is working on it.
	if dir, err := s.repo.CheckedOutIn(ctx, pr.SourceBranch); err != nil {
		return err
	} else if dir != "" {
		return fmt.Errorf("%w: %s is checked out in %s: switch to another branch there, then try again", ErrRule, pr.SourceBranch, dir)
	}
	setup, err := s.agentWithRole(ctx, pr.TargetBranch, "fixer")
	if err != nil {
		return err
	}
	p, err := s.load(ctx, pr.ID)
	if err != nil {
		return err
	}
	from := p.Current().Head
	old, err := s.repo.Resolve(ctx, "refs/heads/"+pr.SourceBranch)
	if err != nil {
		return err
	}
	if old != p.SourceHead() {
		// Someone, or a run that was stopped, already added commits.
		_, err := s.UpdatePR(ctx, pr.ID, setup.Name)
		return err
	}
	if ctx, err = s.startAgent(ctx, setup, is.ID); err != nil {
		return err
	}
	var fixed Fixed
	head, err := s.inClone(ctx, setup.Name, from, func(dir string) (err error) {
		fixed, err = agents.Fix(ctx, AgentTask{Issue: is, PR: pr, Dir: dir, setup: setup})
		return err
	})
	if err != nil {
		return seeLog(ctx, setup, err)
	}
	if head == from && len(fixed.Replies) == 0 {
		return fmt.Errorf("%w: the fixer agent made no commits", ErrRule)
	}
	if head != from {
		if err := s.repo.UpdateBranch(ctx, pr.SourceBranch, head, old); err != nil {
			return err
		}
		if _, err := s.UpdatePR(ctx, pr.ID, setup.Name); err != nil {
			return err
		}
	}
	for _, r := range fixed.Replies {
		r.PR, r.Action, r.AgentName = pr.ID, "reply", setup.Name
		if _, err := s.ChangeThread(ctx, r); err != nil {
			return seeLog(ctx, setup, err)
		}
	}
	return nil
}

// resolveConflict has the fixer agent move an approved PR onto its target,
// where git could not (R-MRG-08). The result is the PR's next revision, to
// review again. If a human has to decide something first, the fixer asks, and
// gets to read the answer in the next run. A person's PR waits for its author
// instead.
//
//	before   revision n:   base ── c1 ── c2     target: base ── ... ── tip
//	after    revision n+1: tip ── c1' ── c2'    refs/mint/rebased/<PR>/<n+1>
func (s *Service) resolveConflict(ctx context.Context, issue, id string, conflict error, agents Agents) error {
	is, err := s.GetIssue(ctx, issue)
	if err != nil {
		return err
	}
	pr, err := s.GetPR(ctx, id)
	if err != nil {
		return err
	}
	if pr.Author.Kind != string(core.Agent) {
		return conflict
	}
	p, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	setup, err := s.agentWithRole(ctx, pr.TargetBranch, "fixer")
	if err != nil {
		return err
	}
	tip, err := s.repo.Resolve(ctx, pr.TargetBranch)
	if err != nil {
		return err
	}
	if ctx, err = s.startAgent(ctx, setup, is.ID); err != nil {
		return err
	}
	zerolog.Ctx(ctx).Info().Str("pr", id).Str("target_tip", tip).Str("conflict", conflict.Error()).Msg("fixer resolves a conflict")
	var fixed Fixed
	head, err := s.inClone(ctx, setup.Name, tip, func(dir string) (err error) {
		fixed, err = agents.Fix(ctx, AgentTask{Issue: is, PR: pr, Dir: dir, Conflict: conflict.Error(), setup: setup})
		return err
	})
	if err != nil {
		return seeLog(ctx, setup, err)
	}
	if fixed.Question != "" {
		_, err := s.SubmitReview(ctx, ReviewInput{PR: id, Revision: pr.Revision, AgentName: setup.Name, Verdict: string(core.Escalate), Escalation: &EscalationInput{
			Trigger: string(core.TriggerJudgement), Question: fixed.Question, Assessment: conflict.Error(),
		}})
		return err
	}
	if err := s.sameCount(ctx, p.Current(), tip, head); err != nil {
		return fmt.Errorf("%w: %w", err, conflict)
	}
	if err := s.noMarkers(ctx, tip, head); err != nil {
		return fmt.Errorf("%w: %w", err, conflict)
	}
	who, err := s.actor(ctx, setup.Name)
	if err != nil {
		return err
	}
	_, err = s.keepRebased(ctx, p, tip, head, who)
	return err
}

// sameCount refuses a resolved conflict that has more or fewer commits than
// the PR: the agent stopped halfway, or left something out.
func (s *Service) sameCount(ctx context.Context, rev core.Revision, tip, head string) error {
	want, err := s.repo.Log(ctx, rev.Base, rev.Head)
	if err != nil {
		return err
	}
	got, err := s.repo.Log(ctx, tip, head)
	if err != nil {
		return err
	}
	if len(got) != len(want) {
		return fmt.Errorf("%w: the fixer agent moved %d of the PR's %d commits", ErrRule, len(got), len(want))
	}
	return nil
}

// noMarkers refuses a resolved conflict that still has the markers git puts
// around the two sides.
func (s *Service) noMarkers(ctx context.Context, tip, head string) error {
	patch, err := s.repo.Diff(ctx, tip, head, 0)
	if err != nil {
		return err
	}
	files, err := core.ParseDiff(patch)
	if err != nil {
		return err
	}
	for _, f := range files {
		for _, h := range f.Hunks {
			for _, l := range h.Lines {
				if l.Kind == core.LineAdded && (strings.HasPrefix(l.Text, "<<<<<<< ") || strings.HasPrefix(l.Text, ">>>>>>> ")) {
					return fmt.Errorf("%w: the fixer agent left conflict markers in %s", ErrRule, f.NewPath)
				}
			}
		}
	}
	return nil
}

// inClone lets an agent work in a temporary clone at commit and returns the
// commit it ended on. It is an error if the agent may not make its commits.
func (s *Service) inClone(ctx context.Context, agent, commit string, work func(dir string) error) (string, error) {
	who, err := core.NewAgent(agent)
	if err != nil {
		return "", err
	}
	dir, remove, err := s.repo.AgentClone(ctx, commit, who)
	if err != nil {
		return "", err
	}
	defer func() {
		if err := remove(); err != nil {
			zerolog.Ctx(ctx).Warn().Str("dir", dir).Err(err).Msg("could not remove agent clone")
		}
	}()
	if err := work(dir); err != nil {
		return "", err
	}
	head, err := s.repo.TakeCommits(ctx, dir)
	if err != nil {
		return "", err
	}
	return head, s.checkAgentCommits(ctx, commit, head)
}
