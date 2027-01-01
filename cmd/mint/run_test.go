package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestRunCommand runs the factory from the command line. Claude Code is
// a stand-in that is not signed in, so what a run can do depends on what an
// issue still needs:
//
//	issues                          exit  stdout
//	none labelled factory           0     how to label one
//	unknown ID                      1     (nothing)
//	one without a PR                1     failed: Claude Code is not signed in
//	one with a PR a human approved  0     done, and the PR is on main
func TestRunCommand(t *testing.T) {
	eval.Backends(t, "E-CLI-01", "E-FAC-01")
	bin := t.TempDir()
	signedOut := "#!/bin/sh\necho '{\"type\":\"result\",\"is_error\":true,\"result\":\"Not logged in\"}'\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(signedOut), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := eval.Repo(t, "Alice")
	mint(t, dir, "init")
	var ready, bare struct{ ID string }
	mintJSON(t, dir, &ready, "add", "feat: ready")
	mintJSON(t, dir, &bare, "add", "feat: bare")

	if out, errOut, code := mint(t, dir, "run"); code != 0 || !strings.Contains(out, "mint label ID factory") {
		t.Errorf("nothing to do: exit %d\n%s%s", code, out, errOut)
	}
	out, _, _ := mint(t, dir, "run", "--json")
	eval.ValidateJSON(t, "run", []byte(out))
	if out, errOut, code := mint(t, dir, "run", ready.ID, "ZZZZZZZZ"); code != 1 || out != "" || !strings.Contains(errOut, "ZZZZZZZZ") {
		t.Errorf("unknown issue: exit %d\n%s%s", code, out, errOut)
	}

	approvedPR(t, dir, ready.ID)
	out, errOut, code := mint(t, dir, "run", ready.ID, bare.ID, "--json")
	eval.ValidateJSON(t, "run", []byte(out))
	eval.ValidateJSON(t, "error", []byte(errOut))
	var got struct{ Results []api.RunResult }
	json.Unmarshal([]byte(out), &got)
	if code != 1 || len(got.Results) != 2 || got.Results[0].Outcome != "done" || got.Results[1].Outcome != "failed" ||
		!strings.Contains(got.Results[1].Why, "Not logged in") {
		t.Fatalf("exit %d: %+v\n%s", code, got.Results, errOut)
	}
	if subject := eval.Git(t, dir, "log", "-1", "--format=%s", "main"); subject != "feat: ready" {
		t.Errorf("main ends with %q, not the approved change", subject)
	}
	out, errOut, _ = mint(t, dir, "run", bare.ID)
	if !strings.Contains(out, api.ShortID(bare.ID)+"  failed   feat: bare\n") || !strings.Contains(errOut, "mint run again") {
		t.Errorf("as text:\n%s%s", out, errOut)
	}
}

// approvedPR opens a PR as the author agent and approves it as Alice.
func approvedPR(t *testing.T, dir, issue string) {
	t.Helper()
	ctx := context.Background()
	eval.Git(t, dir, "checkout", "-qb", "ready")
	if err := os.WriteFile(filepath.Join(dir, "ready.txt"), []byte("ready\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	eval.Git(t, dir, "add", "ready.txt")
	eval.Git(t, dir, "commit", "-qm", "feat: ready")
	eval.Git(t, dir, "checkout", "-q", "main")
	svc, err := api.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	pr, err := svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: ready", Description: "Closes " + issue, SourceBranch: "ready", TargetBranch: "main", AgentName: "author"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"}); err != nil {
		t.Fatal(err)
	}
}

// TestRunStopped: a run that is stopped says how to go on.
func TestRunStopped(t *testing.T) {
	eval.Backends(t, "E-CLI-02")
	dir := eval.Repo(t, "Alice")
	mint(t, dir, "init")
	svc, err := api.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	stopped, stop := context.WithCancel(context.Background())
	stop()
	var out bytes.Buffer
	if err := runFactory(stopped, svc, &common{}, nil, &out); err == nil || !strings.Contains(err.Error(), "mint run again") {
		t.Errorf("stopped run: %v", err)
	}
}
