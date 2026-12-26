package core

import (
	"testing"
	"time"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

var sec = Actor{Name: "Sam", Email: "sec@example.com", Kind: Human}

// step is one action on a PR, given the PR as it stands.
type step func(p *PR, rid string, at time.Time) (Record, error)

func approveBy(a Actor) step {
	return func(p *PR, rid string, at time.Time) (Record, error) { return p.SubmitReview(rid, at, a, Approve, "") }
}

func escalateTo(owners ...string) step {
	return func(p *PR, rid string, at time.Time) (Record, error) {
		return p.Escalate(rid, at, robot, Escalation{Trigger: TriggerCriticalArea, Rule: "auth",
			Question: "Is this token handling safe?", Assessment: "Looks right to me.", Owners: owners})
	}
}

func revise(head string) step {
	return func(p *PR, rid string, at time.Time) (Record, error) { return p.Revise(rid, at, alice, "b1", head) }
}

func requestChangesBy(a Actor) step {
	return func(p *PR, rid string, at time.Time) (Record, error) {
		return p.SubmitReview(rid, at, a, RequestChanges, "Fix it.")
	}
}

// retractLast retracts the latest review, as its reviewer.
func retractLast(p *PR, rid string, at time.Time) (Record, error) {
	r := p.Reviews[len(p.Reviews)-1]
	return p.AmendReview(rid, at, r.Reviewer, r.ID, "", true)
}

func act(a Action) step {
	return func(p *PR, rid string, at time.Time) (Record, error) { return p.Act(rid, at, alice, a) }
}

// prAfter opens a PR by alice, applies the steps one minute apart and
// returns it under the default policy (one human approval).
func prAfter(t *testing.T, steps ...step) *PR {
	t.Helper()
	recs := openPR(t)
	at := t0
	for _, s := range steps {
		at = at.Add(time.Minute)
		r, err := s(replay(t, recs), id(t, at), at)
		if err != nil {
			t.Fatal(err)
		}
		recs = append(recs, r)
	}
	return replay(t, recs)
}

// TestNeedsHumanReview: an active PR waits for a human until one approves
// the current revision and every escalation is resolved (R-UI-05,
// R-CLI-08). Only a person's standing approval counts.
//
//	opened ──► needs a human
//	       ├─► agent approves ───────────────► still needs one
//	       ├─► bob approves ─────────────────► done
//	       │        ├─► new revision ────────► needs one again
//	       │        ├─► bob retracts ────────► needs one again
//	       │        └─► bob requests changes ► needs one again
//	       ├─► escalate to sec, bob approves ► still needs sec
//	       │                    sec approves ► done
//	       └─► draft, or closed ─────────────► nobody's turn
func TestNeedsHumanReview(t *testing.T) {
	eval.Rule(t, "E-CLI-05", "E-UI-01")
	for _, c := range []struct {
		name  string
		steps []step
		want  bool
	}{
		{"opened", nil, true},
		{"agent approves", []step{approveBy(robot)}, true},
		{"human approves", []step{approveBy(bob)}, false},
		{"new revision", []step{approveBy(bob), revise("h2")}, true},
		{"approval retracted", []step{approveBy(bob), retractLast}, true},
		{"approval withdrawn", []step{approveBy(bob), requestChangesBy(bob)}, true},
		{"other human approves an escalation", []step{escalateTo(sec.Email), approveBy(bob)}, true},
		{"asked human approves", []step{escalateTo(sec.Email), approveBy(sec)}, false},
		{"draft", []step{act(ActionDraft)}, false},
		{"closed", []step{act(ActionClose)}, false},
	} {
		if got := prAfter(t, c.steps...).NeedsHumanReview(); got != c.want {
			t.Errorf("%s: needs human review %v, want %v", c.name, got, c.want)
		}
	}
}

// TestEscalationNeedsOwnerApproval: an escalated PR is not approved until a
// human it asked approves the current revision; agent approvals and other
// humans' approvals never resolve it (R-REV-10).
//
//	escalate to sec ──► bob approves ──► still open    (bob was not asked)
//	                └─► agent approves ► still open    (agents never resolve)
//	                └─► sec approves ──► approved
//	                └─► sec approves ──► new revision ──► open again
//	                                                  └─► sec approves ──► approved
//	escalate to nobody ► bob approves ─► approved      (any human may resolve)
func TestEscalationNeedsOwnerApproval(t *testing.T) {
	eval.Rule(t, "E-REV-03")
	cases := []struct {
		name  string
		steps []step
		want  State
	}{
		{"human not asked", []step{escalateTo(sec.Email), approveBy(bob)}, StateOpen},
		{"agent", []step{escalateTo(sec.Email), approveBy(robot)}, StateOpen},
		{"owner", []step{escalateTo(sec.Email), approveBy(sec)}, StateApproved},
		{"owner before the escalation", []step{approveBy(sec), escalateTo(sec.Email)}, StateOpen},
		{"new revision", []step{escalateTo(sec.Email), approveBy(sec), revise("h2")}, StateOpen},
		{"owner approves again", []step{escalateTo(sec.Email), approveBy(sec), revise("h2"), approveBy(sec)}, StateApproved},
		{"no owners", []step{escalateTo(), approveBy(bob)}, StateApproved},
	}
	for _, c := range cases {
		if got := prAfter(t, c.steps...).State; got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}

	// Even when the policy lets agent approvals count, they do not resolve
	// an escalation.
	recs := openPR(t)
	for i, s := range []step{escalateTo(sec.Email), approveBy(robot)} {
		at := t0.Add(time.Duration(i+1) * time.Minute)
		p, _ := Replay(recs, Policy{RequiredApprovals: 1, AgentApprovalsCount: true})
		r, err := s(p, id(t, at), at)
		if err != nil {
			t.Fatal(err)
		}
		recs = append(recs, r)
	}
	if p, _ := Replay(recs, Policy{RequiredApprovals: 1, AgentApprovalsCount: true}); p.State != StateOpen || len(p.OpenEscalations()) != 1 {
		t.Errorf("agent approval with agents counting: %s, %d open escalations", p.State, len(p.OpenEscalations()))
	}
}
