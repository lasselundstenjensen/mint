package system

import (
	"errors"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
)

// TestAgentsAreNotTheirHuman: agents that run on Alice's machine have
// their own identity, so reviews of an agent's PR are not taken for
// self-approval, while the author still cannot approve (R-AGT-08).
//
//	PR opened by   approved by          result
//	author agent   the author agent     refused
//	author agent   the reviewer agent   recorded, advisory: still open
//	author agent   Alice                approved
func TestAgentsAreNotTheirHuman(t *testing.T) {
	_, svc := setUp(t, "Alice")
	pr := must[*api.PR](t)(svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: x", AgentName: "author"}))
	if pr.Author.Email != "author@agents.mint.invalid" || pr.Author.Kind != "agent" {
		t.Errorf("author: %+v", pr.Author)
	}
	approve := func(agent string) (*api.PR, error) {
		return svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve", AgentName: agent})
	}
	if _, err := approve("author"); !errors.Is(err, api.ErrRule) {
		t.Errorf("the author's own approval: %v, want a rule violation", err)
	}
	if got := must[*api.PR](t)(approve("reviewer")); got.State != "open" {
		t.Errorf("after the reviewer agent: %s, want open", got.State)
	}
	if got := must[*api.PR](t)(approve("")); got.State != "approved" {
		t.Errorf("after Alice: %s, want approved", got.State)
	}
}
