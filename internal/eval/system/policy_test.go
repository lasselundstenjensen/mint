package system

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// policyPR sets mint up with policy as the content of .mint/policy.yaml (no
// file when policy is ""), opens a PR as Alice and returns the service with
// Bob as the reviewer.
func policyPR(t *testing.T, policy string) (*api.Service, *api.PR) {
	t.Helper()
	dir := eval.Repo(t, "Alice")
	if _, err := api.Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, ".mint", "policy.yaml")
	if policy == "" {
		eval.Git(t, dir, "rm", "-q", file)
	} else {
		if err := os.WriteFile(file, []byte(policy), 0o644); err != nil {
			t.Fatal(err)
		}
		eval.Git(t, dir, "add", file)
	}
	eval.Git(t, dir, "commit", "-qm", "chore: set policy")
	eval.Git(t, dir, "checkout", "-q", "-b", "feat/x")
	eval.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "feat: x")
	svc := must[*api.Service](t)(api.Open(ctx, dir))
	pr := must[*api.PR](t)(svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: x"}))
	eval.Identity(t, dir, "Bob")
	return svc, pr
}

// TestPolicyFromCommittedFile: with no policy file the default applies (one
// human approval, agent approvals advisory); a committed policy file
// replaces it (R-POL-01, R-POL-04).
func TestPolicyFromCommittedFile(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-POL-02") {
		t.Run(backend, func(t *testing.T) {
			svc, pr := policyPR(t, "")
			p := must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve", AgentName: "reviewer"}))
			if p.State != "open" {
				t.Errorf("default policy, agent approval: %s, want open", p.State)
			}
			p = must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"}))
			if p.State != "approved" {
				t.Errorf("default policy, human approval: %s, want approved", p.State)
			}

			svc, pr = policyPR(t, "required_approvals: 1\nagent_approvals_count: true\n")
			p = must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve", AgentName: "reviewer"}))
			if p.State != "approved" {
				t.Errorf("agent approvals count, agent approval: %s, want approved", p.State)
			}
		})
	}
}

// TestPolicyAtBase: a PR that edits the policy file is judged under the
// policy of its target branch, not the one it proposes (R-POL-03).
func TestPolicyAtBase(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-POL-01") {
		t.Run(backend, func(t *testing.T) {
			dir := eval.Repo(t, "Alice")
			if _, err := api.Init(ctx, dir); err != nil {
				t.Fatal(err)
			}
			eval.Git(t, dir, "checkout", "-q", "-b", "feat/agents-approve")
			write(t, dir, ".mint/policy.yaml", "required_approvals: 1\nagent_approvals_count: true\n")
			eval.Git(t, dir, "commit", "-qam", "chore: let agent approvals count")
			svc := must[*api.Service](t)(api.Open(ctx, dir))
			pr := must[*api.PR](t)(svc.OpenPR(ctx, api.OpenPRInput{Title: "chore: let agent approvals count"}))
			eval.Identity(t, dir, "Bob")
			p := must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve", AgentName: "reviewer"}))
			if p.State != "open" {
				t.Errorf("agent approval under the proposed policy: %s, want open", p.State)
			}
		})
	}
}

// TestCriticalAreasRouteToOwners: a PR touching a configured critical area
// names that area and its owners; other paths name none (R-REV-11).
func TestCriticalAreasRouteToOwners(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-REV-05") {
		t.Run(backend, func(t *testing.T) {
			dir := eval.Repo(t, "Alice")
			if _, err := api.Init(ctx, dir); err != nil {
				t.Fatal(err)
			}
			write(t, dir, ".mint/policy.yaml", "critical_areas:\n"+
				"  - name: auth\n    paths: [\"auth/**\"]\n    owners: [sec@example.com]\n"+
				"  - name: docs\n    paths: [\"docs/**\"]\n")
			eval.Git(t, dir, "commit", "-qam", "chore: configure critical areas")
			eval.Git(t, dir, "checkout", "-q", "-b", "feat/x")
			write(t, dir, "auth/login.go", "package auth\n")
			write(t, dir, "main.go", "package main\n")
			eval.Git(t, dir, "add", ".")
			eval.Git(t, dir, "commit", "-qm", "feat: add login")
			svc := must[*api.Service](t)(api.Open(ctx, dir))
			pr := must[*api.PR](t)(svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: add login"}))
			got := must[*api.PR](t)(svc.GetPR(ctx, pr.ID)).CriticalAreas
			if len(got) != 1 || got[0].Name != "auth" || len(got[0].Paths) != 1 || got[0].Paths[0] != "auth/login.go" ||
				len(got[0].Owners) != 1 || got[0].Owners[0] != "sec@example.com" {
				t.Fatalf("critical areas: %+v", got)
			}
		})
	}
}

// TestEscalationRoutedToAreaOwners: an agent escalating a PR that touches a
// critical area records the trigger, the area, its question and assessment,
// and asks that area's owners, and only an owner's approval resolves it
// (R-REV-09, R-REV-10, R-REV-11).
func TestEscalationRoutedToAreaOwners(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-REV-03", "E-REV-04", "E-REV-05") {
		t.Run(backend, func(t *testing.T) {
			dir := eval.Repo(t, "Alice")
			if _, err := api.Init(ctx, dir); err != nil {
				t.Fatal(err)
			}
			write(t, dir, ".mint/policy.yaml", "critical_areas:\n"+
				"  - name: auth\n    paths: [\"auth/**\"]\n    owners: [sec@example.com]\n")
			eval.Git(t, dir, "commit", "-qam", "chore: configure critical areas")
			eval.Git(t, dir, "checkout", "-q", "-b", "feat/x")
			write(t, dir, "auth/login.go", "package auth\n")
			eval.Git(t, dir, "add", ".")
			eval.Git(t, dir, "commit", "-qm", "feat: add login")
			svc := must[*api.Service](t)(api.Open(ctx, dir))
			pr := must[*api.PR](t)(svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: add login"}))
			eval.Identity(t, dir, "Bob")

			p := must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "escalate", AgentName: "reviewer",
				Escalation: &api.EscalationInput{Trigger: "critical-area", Rule: "auth",
					Question: "Is a session cookie without SameSite acceptable?", Assessment: "Otherwise the change looks right."}}))
			e := p.Reviews[0].Escalation
			if e == nil || e.Trigger != "critical-area" || e.Rule != "auth" || e.Question == "" || e.Assessment == "" ||
				len(e.Owners) != 1 || e.Owners[0] != "sec@example.com" {
				t.Fatalf("escalation: %+v", e)
			}
			ref := "refs/mint/pr/" + pr.ID
			for _, n := range strings.Fields(eval.Git(t, dir, "ls-tree", "--name-only", "-r", ref)) {
				eval.ValidateJSON(t, "record", []byte(eval.Git(t, dir, "cat-file", "-p", ref+":"+n)))
			}

			// Only an asked human resolves the escalation (R-REV-10).
			if len(p.OpenEscalations) != 1 {
				t.Fatalf("open escalations: %v", p.OpenEscalations)
			}
			p = must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"}))
			if p.State != "open" || len(p.OpenEscalations) != 1 {
				t.Errorf("approved by Bob, who was not asked: %s, open escalations %v", p.State, p.OpenEscalations)
			}
			eval.Identity(t, dir, "Sec")
			p = must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"}))
			if p.State != "approved" || len(p.OpenEscalations) != 0 {
				t.Errorf("approved by the area's owner: %s, open escalations %v", p.State, p.OpenEscalations)
			}
			eval.Identity(t, dir, "Bob")

			_, err := svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "escalate", AgentName: "reviewer"})
			if !errors.Is(err, api.ErrRule) {
				t.Errorf("escalate without details: %v, want a rule violation", err)
			}
		})
	}
}

// TestEscalationTakesNoOtherText: an escalate review is its question and
// assessment (R-REV-09). A body or line comments sent along are refused,
// so nothing the reviewer wrote is lost without them knowing.
//
//	escalation +            result
//	nothing                 recorded
//	body                    rule violation, nothing recorded
//	line comment            rule violation, nothing recorded
func TestEscalationTakesNoOtherText(t *testing.T) {
	dir := eval.Repo(t, "Alice")
	if _, err := api.Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	eval.Git(t, dir, "checkout", "-q", "-b", "feat/x")
	write(t, dir, "a.txt", "a\n")
	eval.Git(t, dir, "add", ".")
	eval.Git(t, dir, "commit", "-qm", "feat: x")
	svc := must[*api.Service](t)(api.Open(ctx, dir))
	pr := must[*api.PR](t)(svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: x"}))
	in := api.ReviewInput{PR: pr.ID, Verdict: "escalate", AgentName: "reviewer",
		Escalation: &api.EscalationInput{Trigger: "judgement", Question: "Is a.txt the right name?", Assessment: "It is vague."}}

	withBody, withComment := in, in
	withBody.Body = "Also see the readme."
	withComment.Comments = []api.CommentInput{{Path: "a.txt", StartLine: 1, Body: "Why?"}}
	for name, in := range map[string]api.ReviewInput{"body": withBody, "line comment": withComment} {
		if _, err := svc.SubmitReview(ctx, in); !errors.Is(err, api.ErrRule) {
			t.Errorf("escalate with a %s: %v, want a rule violation", name, err)
		}
	}
	if p := must[*api.PR](t)(svc.GetPR(ctx, pr.ID)); len(p.Reviews) != 0 {
		t.Errorf("%d reviews recorded, want none", len(p.Reviews))
	}
	if p := must[*api.PR](t)(svc.SubmitReview(ctx, in)); len(p.OpenEscalations) != 1 {
		t.Errorf("open escalations: %v, want 1", p.OpenEscalations)
	}
}
