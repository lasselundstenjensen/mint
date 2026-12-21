package core

import (
	"errors"
	"testing"
	"time"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

var robot = Actor{Name: "Reviewer", Email: "reviewer@agents.mint.invalid", Kind: Agent}

// reviewed opens a PR by alice, adds one review per (reviewer, verdict) pair
// in order, and replays it under pol. Each review is checked against the PR
// as it stands after the reviews before it, the way the API does it:
//
//	openPR ──► records: [opened]
//	              │
//	              ▼
//	   ┌──► Replay(records, pol) ──► PR with state under pol
//	   │          │
//	   │          ▼
//	   │    SubmitReview(next reviewer, verdict)
//	   │          │
//	   │          ├── rule violation (e.g. self-approval) ──► return the error
//	   │          ▼
//	   └─── records += review   (repeat for each pair)
//	              │
//	              ▼
//	   Replay(records, pol) ──► the PR whose State the test checks
//
// For example reviewed(t, pol, robot, Approve, bob, Approve) gives the PR
// after an agent approval followed by Bob's approval.
func reviewed(t *testing.T, pol Policy, reviews ...any) (*PR, error) {
	t.Helper()
	recs := openPR(t)
	at := t0
	for i := 0; i < len(reviews); i += 2 {
		at = at.Add(time.Minute)
		p, err := Replay(recs, pol)
		if err != nil {
			t.Fatal(err)
		}
		r, err := p.SubmitReview(id(t, at), at, reviews[i].(Actor), reviews[i+1].(Verdict), "x")
		if err != nil {
			return nil, err
		}
		recs = append(recs, r)
	}
	return Replay(recs, pol)
}

// TestPolicySettings: the policy's approval count, agent approvals and
// self-approval settings decide when a PR is approved (R-POL-02, R-POL-04).
func TestPolicySettings(t *testing.T) {
	eval.Rule(t, "E-POL-02")
	one := Policy{RequiredApprovals: 1}
	if p, _ := reviewed(t, one, robot, Approve); p.State != StateOpen {
		t.Errorf("an agent approval alone: %s, want open", p.State)
	}
	if p, _ := reviewed(t, one, robot, Approve, bob, Approve); p.State != StateApproved {
		t.Errorf("an agent and a human approval: %s, want approved", p.State)
	}
	if _, err := reviewed(t, one, alice, Approve); !errors.Is(err, ErrRule) {
		t.Errorf("self-approval: %v, want a rule violation", err)
	}
	two := Policy{RequiredApprovals: 2}
	if p, _ := reviewed(t, two, bob, Approve); p.State != StateOpen {
		t.Errorf("1 of 2 approvals: %s, want open", p.State)
	}
	if p, _ := reviewed(t, two, bob, Approve, carol, Approve); p.State != StateApproved {
		t.Errorf("2 of 2 approvals: %s, want approved", p.State)
	}
	if p, _ := reviewed(t, two, bob, Approve, bob, Approve); p.State != StateOpen {
		t.Errorf("the same reviewer twice counts once: %s, want open", p.State)
	}
	agents := Policy{RequiredApprovals: 1, AgentApprovalsCount: true}
	if p, _ := reviewed(t, agents, robot, Approve); p.State != StateApproved {
		t.Errorf("agent approval when agents count: %s, want approved", p.State)
	}
	self := Policy{RequiredApprovals: 1, AllowSelfApproval: true}
	if p, err := reviewed(t, self, alice, Approve); err != nil || p.State != StateApproved {
		t.Errorf("self-approval when allowed: %v, want approved", err)
	}
	// Any request for changes blocks, whoever made it.
	if p, _ := reviewed(t, two, bob, Approve, carol, Approve, robot, RequestChanges); p.State != StateChangesRequested {
		t.Errorf("agent requests changes: %s, want changes_requested", p.State)
	}
}
