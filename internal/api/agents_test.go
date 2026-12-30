package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestAgentWithRole: the agents of a branch are those committed at its tip,
// so a PR cannot change the agent that reviews it (ADR 0012).
//
//	main      .mint/agents.yaml: reviewer, prompt "You review ..."   ◄── used
//	feat/x    .mint/agents.yaml: none                                ◄── checked out
func TestAgentWithRole(t *testing.T) {
	dir := eval.Repo(t, "Alice")
	if _, err := Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	commit := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, ".mint", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		eval.Git(t, dir, "commit", "-qam", "chore: change "+name)
	}
	eval.Git(t, dir, "checkout", "-qb", "feat/x")
	commit("agents.yaml", "agents: []\n")
	svc, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}

	first, err := svc.agentWithRole(ctx, "main", "reviewer")
	if err != nil || first.Name != "reviewer" || first.Version != "1" || !strings.HasPrefix(first.prompt, "You review") {
		t.Fatalf("on main: %+v, %v", first, err)
	}
	if _, err := svc.agentWithRole(ctx, "main", "architect"); err == nil || !strings.Contains(err.Error(), ".mint/agents.yaml on main lists no architect") {
		t.Errorf("no architect: %v", err)
	}
	if _, err := svc.agentWithRole(ctx, "feat/x", "reviewer"); err == nil || !strings.Contains(err.Error(), "on feat/x lists no reviewer") {
		t.Errorf("no agents: %v", err)
	}

	// Any change to the setup, also to the prompt alone, gives another hash.
	eval.Git(t, dir, "checkout", "-q", "main")
	commit("reviewer.md", "Be kind.\n")
	second, err := svc.agentWithRole(ctx, "main", "reviewer")
	if err != nil {
		t.Fatal(err)
	}
	h1, err1 := first.hash()
	h2, err2 := second.hash()
	if err1 != nil || err2 != nil || len(h1) != 64 || h1 == h2 {
		t.Errorf("hashes %s (%v) and %s (%v), want two different ones", h1, err1, h2, err2)
	}
	eval.Git(t, dir, "rm", "-q", ".mint/reviewer.md")
	eval.Git(t, dir, "commit", "-qm", "chore: drop the prompt")
	if _, err := svc.agentWithRole(ctx, "main", "reviewer"); err == nil || !strings.Contains(err.Error(), "prompt file .mint/reviewer.md is missing") {
		t.Errorf("no prompt: %v", err)
	}
}
