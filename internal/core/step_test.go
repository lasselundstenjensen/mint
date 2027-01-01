package core

import (
	"strings"
	"testing"
	"time"
)

// TestNextStep: what the factory does next for an issue follows from the
// records alone, so a run that was stopped continues where it was
// (R-FAC-02, R-FAC-03).
//
//	issue and its linked PRs                        next step
//	---------------------------------------------   ---------
//	closed                                          done
//	open, no PR                                     author
//	... an agent asked something on the issue       wait
//	... a person then commented or edited the issue author
//	... only a label changed since the question     wait
//	only a PR closed without landing                author
//	PR landed                                       done
//	PR landed, then the issue was reopened          author
//	PR open, current revision not reviewed          review
//	... reviewed by an agent, approval is advisory  wait
//	... escalated                                   wait
//	... an agent's review of the previous revision  review
//	... the agent retracted its review              review
//	changes requested, PR by an agent               fix
//	... an agent answered all comments, no changes  wait
//	... a person then answered the agent            fix
//	changes requested, PR by a human                wait
//	draft                                           wait
//	approved                                        land
//	approved, a required check has not passed       wait
//	one PR closed, a later one open                 the open one's step
func TestNextStep(t *testing.T) {
	at := func(minutes int) time.Time { return t0.Add(time.Duration(minutes) * time.Minute) }
	issue := func(state IssueState) *Issue { return &Issue{ID: "I", State: state} }
	open := issue(IssueOpen)
	reopened := &Issue{ID: "I", State: IssueOpen, Records: []Record{{Type: RecordIssueReopened, At: at(9)}}}
	said := func(by Actor, t RecordType) Record { return Record{Type: t, Actor: by, Comment: "Per item?"} }
	asked := func(then ...Record) *Issue {
		return &Issue{ID: "I", State: IssueOpen, Records: append([]Record{said(alice, RecordIssueOpened), said(robot, RecordIssueCommented)}, then...)}
	}
	review := func(revision int, by Actor, v Verdict) ReviewEntry {
		return ReviewEntry{Review: Review{Revision: revision, Verdict: v}, Reviewer: by}
	}
	pr := func(state State, author Actor, reviews ...ReviewEntry) *PR {
		return &PR{ID: "P", State: state, Author: author, Updated: at(5),
			Revisions: []Revision{{Number: 1}, {Number: 2}}, Reviews: reviews}
	}
	commented := func(threads ...Thread) ReviewEntry {
		r := review(2, robot, RequestChanges)
		r.Threads = threads
		return r
	}
	declined := Thread{Replies: []Reply{{Author: robot}}}
	argued := Thread{Replies: []Reply{{Author: robot}, {Author: bob}}}
	retracted := review(2, robot, Approve)
	retracted.Retracted = true
	unchecked := pr(StateApproved, robot)
	unchecked.Policy.RequiredChecks = []string{"unit"}
	closed := pr(StateClosed, robot)
	closed.ID = "OLD"

	for _, c := range []struct {
		name  string
		issue *Issue
		prs   []*PR
		want  StepKind
		why   string // part of the reason to wait
	}{
		{"issue closed", issue(IssueClosed), []*PR{pr(StateOpen, robot)}, StepDone, ""},
		{"no PR", open, nil, StepAuthor, ""},
		{"asked", asked(), nil, StepWait, "Per item?"},
		{"asked, then labelled", asked(said(alice, RecordIssueLabelled)), nil, StepWait, "Per item?"},
		{"asked, answered", asked(said(alice, RecordIssueCommented)), nil, StepAuthor, ""},
		{"asked, issue edited", asked(said(alice, RecordIssueEdited)), nil, StepAuthor, ""},
		{"asked, PR opened by hand", asked(), []*PR{pr(StateApproved, alice)}, StepLand, ""},
		{"PR closed", open, []*PR{closed}, StepAuthor, ""},
		{"landed", open, []*PR{pr(StateMerged, robot)}, StepDone, ""},
		{"landed, reopened", reopened, []*PR{pr(StateMerged, robot)}, StepAuthor, ""},
		{"not reviewed", open, []*PR{pr(StateOpen, robot)}, StepReview, ""},
		{"only a human commented", open, []*PR{pr(StateOpen, robot, review(2, bob, Comment))}, StepReview, ""},
		{"agent approved", open, []*PR{pr(StateOpen, robot, review(2, robot, Approve))}, StepWait, "human"},
		{"escalated", open, []*PR{pr(StateOpen, robot, review(2, robot, Escalate))}, StepWait, "human"},
		{"old revision reviewed", open, []*PR{pr(StateOpen, robot, review(1, robot, Approve))}, StepReview, ""},
		{"review retracted", open, []*PR{pr(StateOpen, robot, retracted)}, StepReview, ""},
		{"changes requested", open, []*PR{pr(StateChangesRequested, robot)}, StepFix, ""},
		{"declined", open, []*PR{pr(StateChangesRequested, robot, commented(declined, declined))}, StepWait, "see its replies"},
		{"declined, one not answered", open, []*PR{pr(StateChangesRequested, robot, commented(declined, Thread{}))}, StepFix, ""},
		{"declined, then answered", open, []*PR{pr(StateChangesRequested, robot, commented(argued))}, StepFix, ""},
		{"changes requested of a human", open, []*PR{pr(StateChangesRequested, alice)}, StepWait, "Alice"},
		{"draft", open, []*PR{pr(StateDraft, alice)}, StepWait, "draft"},
		{"approved", open, []*PR{pr(StateApproved, robot)}, StepLand, ""},
		{"check missing", open, []*PR{unchecked}, StepWait, `check "unit"`},
		{"closed, then another", open, []*PR{closed, pr(StateApproved, robot)}, StepLand, ""},
	} {
		got := NextStep(c.issue, c.prs)
		if got.Kind != c.want || !strings.Contains(got.Why, c.why) || (got.Kind == StepWait) != (got.Why != "") {
			t.Errorf("%s: %+v, want %s because %q", c.name, got, c.want, c.why)
		}
		if needsPR := len(c.prs) > 0 && c.want != StepAuthor && c.issue.State == IssueOpen; needsPR != (got.PR == "P") {
			t.Errorf("%s: step names PR %q", c.name, got.PR)
		}
	}
}
