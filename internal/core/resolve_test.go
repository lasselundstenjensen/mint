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

// stateAfter opens a PR by alice, applies the steps one minute apart and
// returns its state under the default policy (one human approval).
func stateAfter(t *testing.T, steps ...step) State {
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
	return replay(t, recs).State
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
		if got := stateAfter(t, c.steps...); got != c.want {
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
