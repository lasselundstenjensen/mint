package core

import (
	"fmt"
	"strings"
)

// StepKind is what the factory does next for an issue (R-FAC-02).
type StepKind string

const (
	StepAuthor StepKind = "author" // the author agent opens a PR
	StepReview StepKind = "review" // the reviewer agent reviews the current revision
	StepFix    StepKind = "fix"    // the fixer agent answers the requested changes
	StepLand   StepKind = "land"   // mint lands the PR
	StepWait   StepKind = "wait"   // a human has to do something
	StepDone   StepKind = "done"   // nothing is left to do
)

// Step is the next step for an issue.
type Step struct {
	Kind StepKind
	PR   string // the PR it is about, for done the one that landed; empty if there is none
	Why  string // for wait: what the factory waits for
}

// NextStep decides what the factory does next for an issue, given the PRs
// linked to it. It looks at the records only and keeps nothing of its
// own, so a stopped run continues where it was, and an issue with an open
// PR never gets a second one (R-FAC-03).
func NextStep(issue *Issue, prs []*PR) Step {
	if issue.State == IssueClosed {
		return Step{Kind: StepDone}
	}
	for _, p := range prs {
		if !p.Terminal() {
			return nextForPR(p)
		}
	}
	for _, p := range prs {
		if p.State == StateMerged && !issue.reopenedAfter(p) {
			return Step{Kind: StepDone, PR: p.ID}
		}
	}
	if q := issue.OpenQuestion(); q != nil {
		return Step{Kind: StepWait, Why: fmt.Sprintf("%s asks: %s", q.Actor.Name, q.Comment)}
	}
	return Step{Kind: StepAuthor}
}

func nextForPR(p *PR) Step {
	wait := func(why string) Step { return Step{Kind: StepWait, PR: p.ID, Why: why} }
	switch {
	case p.State == StateDraft:
		return wait("the PR is a draft")
	case p.State == StateChangesRequested && p.Author.Kind == Agent && p.declined():
		return wait("the fixer left the code as it is, see its replies: resolve or answer them, or review the PR")
	case p.State == StateChangesRequested && p.Author.Kind == Agent:
		return Step{Kind: StepFix, PR: p.ID}
	case p.State == StateChangesRequested:
		return wait(fmt.Sprintf("%s has to answer the requested changes", p.Author.Name))
	case p.State == StateApproved:
		if err := p.ReadyToLand(); err != nil {
			return wait(strings.TrimPrefix(err.Error(), ErrRule.Error()+": "))
		}
		return Step{Kind: StepLand, PR: p.ID}
	case !p.agentReviewed():
		return Step{Kind: StepReview, PR: p.ID}
	}
	return wait("a human has to review the PR")
}

// agentReviewed reports whether an agent reviewed the current revision.
func (p *PR) agentReviewed() bool {
	for _, r := range p.Reviews {
		if r.Revision == p.Current().Number && r.Reviewer.Kind == Agent && !r.Retracted {
			return true
		}
	}
	return false
}

// declined reports whether an agent answered every line comment that asks
// for changes to the current revision. Had it changed the code, there would
// be a new revision.
func (p *PR) declined() bool {
	answered := 0
	for _, r := range p.Reviews {
		if r.Revision != p.Current().Number || r.Verdict != RequestChanges || r.Retracted {
			continue
		}
		for _, th := range r.Threads {
			if n := len(th.Replies); n == 0 || th.Replies[n-1].Author.Kind != Agent {
				return false
			}
			answered++
		}
	}
	return answered > 0
}

// reopenedAfter reports whether the issue was reopened after p landed:
// that PR was then not enough.
func (i *Issue) reopenedAfter(p *PR) bool {
	for _, r := range i.Records {
		if r.Type == RecordIssueReopened && r.At.After(p.Updated) {
			return true
		}
	}
	return false
}

// OpenQuestion is the agent's comment that nobody has answered yet, nil if
// there is none. An agent comments on an issue only to ask for what it needs
// to go on; a person answers with a comment or by editing the issue.
func (i *Issue) OpenQuestion() *Record {
	for n := len(i.Records) - 1; n >= 0; n-- {
		switch r := &i.Records[n]; {
		case r.Type != RecordIssueCommented && r.Type != RecordIssueEdited:
		case r.Type == RecordIssueCommented && r.Actor.Kind == Agent:
			return r
		default:
			return nil
		}
	}
	return nil
}
