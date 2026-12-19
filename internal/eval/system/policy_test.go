package system

import (
	"os"
	"path/filepath"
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
