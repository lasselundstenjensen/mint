package system

import (
	"errors"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestAgentsAreNotTheirHuman: agents that run on Alice's machine have
// their own identity, so reviews of an agent's PR are not taken for
// self-approval, while the author still cannot approve (R-AGT-08).
//
//	PR opened by   approved by          result
//	author agent   the author agent     refused
//	author agent   the reviewer agent   recorded, advisory: still open
//	author agent   Alice, with git set  refused: whose approval is it?
//	               to an agent's email
//	author agent   Alice                approved
func TestAgentsAreNotTheirHuman(t *testing.T) {
	dir, svc := setUp(t, "Alice")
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
	eval.Git(t, dir, "config", "user.email", "reviewer@agents.mint.invalid")
	if _, err := approve(""); !errors.Is(err, api.ErrRule) || !strings.Contains(err.Error(), "git config user.email") {
		t.Errorf("a human with an agent's email: %v, want refused with what to run", err)
	}
	eval.Identity(t, dir, "Alice")
	if got := must[*api.PR](t)(approve("")); got.State != "approved" {
		t.Errorf("after Alice: %s, want approved", got.State)
	}
}
