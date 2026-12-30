package api

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/config"
	"github.com/lasselundstenjensen/mint/internal/core"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

var ctx = context.Background()

func readMint(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	entries, _ := os.ReadDir(filepath.Join(dir, config.Dir))
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, config.Dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = string(b)
	}
	return out
}

// assertClean checks E-CORE-01: fsck is clean and nothing is left
// uncommitted in the working tree.
func assertClean(t *testing.T, dir string) {
	t.Helper()
	eval.Git(t, dir, "fsck", "--no-progress")
	if st := eval.Git(t, dir, "status", "--porcelain", "--untracked-files=all"); st != "" {
		t.Fatalf("working tree changed:\n%s", st)
	}
}

func TestInitSetsUpAndIsIdempotent(t *testing.T) {
	eval.Rule(t, "E-CLI-04", "E-CORE-01", "E-CORE-05", "E-HAR-06")
	for name, dir := range map[string]string{"with commits": eval.Repo(t, "Alice"), "unborn": t.TempDir()} {
		if name == "unborn" {
			eval.Git(t, dir, "init", "-q", "-b", "main")
			eval.Identity(t, dir, "Alice")
		}
		remote := t.TempDir()
		eval.Git(t, remote, "init", "-q", "--bare")
		eval.Git(t, dir, "remote", "add", "origin", remote)

		res, err := Init(ctx, dir)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		// One setup commit, then one that ignores the log files.
		if res.From != 0 || res.Layout != config.Layout || len(res.Commits) != 2 || len(res.Remotes) != 1 {
			t.Fatalf("%s: %+v", name, res)
		}
		got := readMint(t, dir)
		for n, want := range config.Defaults() {
			if got[n] != string(want) {
				t.Errorf("%s: %s differs from the default", name, n)
			}
		}
		if len(got) != 7 {
			t.Errorf("%s: .mint/ holds %d files, want config, policy, labels, agents and their three prompts only (no eval files)", name, len(got))
		}
		files := eval.Git(t, dir, "show", "--name-only", "--format=", "HEAD~1")
		if files != ".mint/agents.yaml\n.mint/author.md\n.mint/config.yaml\n.mint/fixer.md\n.mint/labels.yaml\n.mint/policy.yaml\n.mint/reviewer.md" {
			t.Errorf("%s: init commit touches %q", name, files)
		}
		msg := eval.Git(t, dir, "log", "-1", "--format=%B", "HEAD~1")
		if err := core.CheckCommitMessage(msg); err != nil {
			t.Errorf("%s: init commit: %v", name, err)
		}
		if f := eval.Git(t, dir, "config", "--get-all", "remote.origin.fetch"); !strings.Contains(f, "refs/mint/*:refs/mint/*") {
			t.Errorf("%s: refspec missing: %s", name, f)
		}
		assertClean(t, dir)

		head := eval.Git(t, dir, "rev-parse", "HEAD")
		res, err = Init(ctx, dir)
		if err != nil || len(res.Commits) != 0 || res.From != config.Layout {
			t.Fatalf("%s: second init: %+v %v", name, res, err)
		}
		if eval.Git(t, dir, "rev-parse", "HEAD") != head {
			t.Fatalf("%s: second init made a commit", name)
		}
	}
}

func TestInitOnlyCommitsMint(t *testing.T) {
	eval.Rule(t, "E-CORE-01")
	dir := eval.Repo(t, "Alice")
	os.WriteFile(filepath.Join(dir, "staged.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "untracked.txt"), []byte("y"), 0o644)
	eval.Git(t, dir, "add", "staged.txt")
	if _, err := Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if files := eval.Git(t, dir, "show", "--name-only", "--format=", "HEAD"); strings.Contains(files, ".txt") {
		t.Fatalf("init committed user files: %s", files)
	}
	if st := eval.Git(t, dir, "status", "--porcelain"); st != "A  staged.txt\n?? untracked.txt" {
		t.Fatalf("user's changes were touched: %q", st)
	}
}

func TestInitRefusesStrayFilesAndDirtyMint(t *testing.T) {
	eval.Rule(t, "E-CLI-02")
	dir := eval.Repo(t, "Alice")
	os.MkdirAll(filepath.Join(dir, ".mint"), 0o755)
	os.WriteFile(filepath.Join(dir, ".mint", "notes.txt"), []byte("x"), 0o644)
	if _, err := Init(ctx, dir); err == nil || !strings.Contains(err.Error(), "run mint init again") {
		t.Fatalf("stray files: %v", err)
	}
	os.Remove(filepath.Join(dir, ".mint", "notes.txt"))
	if _, err := Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	// A pending migration refuses to start while .mint/ has uncommitted edits.
	os.WriteFile(filepath.Join(dir, ".mint", "policy.yaml"), []byte("required_approvals: 2\n"), 0o644)
	if _, err := initWith(ctx, dir, twoSteps(nil)); err == nil || !strings.Contains(err.Error(), "commit or stash them") {
		t.Fatalf("dirty .mint: %v", err)
	}
}

// twoSteps migrates the default files two layouts past the current one
// (L+1 and L+2, L = config.Layout). fail, if set, replaces step L+1 -> L+2.
func twoSteps(fail func(config.Files) (config.Files, error)) config.Migrator {
	bump := func(to int) func(config.Files) (config.Files, error) {
		return func(f config.Files) (config.Files, error) {
			f[config.ConfigFile] = []byte(strings.Replace(string(f[config.ConfigFile]),
				"layout: "+itoa(to-1), "layout: "+itoa(to), 1))
			f["board.yaml"] = append(f["board.yaml"], []byte("# added at layout "+itoa(to)+"\n")...)
			return f, nil
		}
	}
	l := config.Layout
	last := bump(l + 2)
	if fail != nil {
		last = fail
	}
	return config.Migrator{Layout: l + 2, Steps: []config.Step{
		{From: l, Title: "Add board.yaml.", Apply: bump(l + 1)},
		{From: l + 1, Title: "Extend board.yaml.", Apply: last},
	}}
}

func itoa(n int) string { return string(rune('0' + n)) }

func TestInitMigratesOneStepPerCommit(t *testing.T) {
	eval.Rule(t, "E-NF-02", "E-CORE-05")
	dir := eval.Repo(t, "Alice")
	if _, err := Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	// A PR recorded at layout 1 must stay readable after migrating.
	eval.Git(t, dir, "checkout", "-q", "-b", "feat/x")
	eval.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "feat: x")
	svc, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	pr, err := svc.OpenPR(ctx, OpenPRInput{Title: "feat: x"})
	if err != nil {
		t.Fatal(err)
	}
	eval.Git(t, dir, "checkout", "-q", "main")

	res, err := initWith(ctx, dir, twoSteps(nil))
	if err != nil {
		t.Fatal(err)
	}
	if res.From != config.Layout || res.Layout != config.Layout+2 || len(res.Commits) != 2 {
		t.Fatalf("%+v", res)
	}
	for i, c := range res.Commits {
		if err := core.CheckCommitMessage(c.Message); err != nil {
			t.Errorf("step %d: %v", i, err)
		}
		cfg := eval.Git(t, dir, "show", c.SHA+":.mint/config.yaml")
		if want := config.Layout + 1 + i; !strings.Contains(cfg, "layout: "+itoa(want)) {
			t.Errorf("commit %d does not hold layout %d:\n%s", i, want, cfg)
		}
	}
	if eval.Git(t, dir, "rev-parse", "HEAD~1") != res.Commits[0].SHA {
		t.Fatal("steps are not consecutive commits")
	}
	if !strings.Contains(readMint(t, dir)["board.yaml"], "layout "+itoa(config.Layout+2)) {
		t.Fatal("the last step was not applied")
	}
	assertClean(t, dir)
	if _, err := svc.GetPR(ctx, pr.ID); err != nil {
		t.Fatalf("record unreadable after migration: %v", err)
	}
}

func TestFailedStepLeavesRepoUnchanged(t *testing.T) {
	eval.Rule(t, "E-NF-02")
	failures := map[string]config.Migrator{
		"step error": twoSteps(func(config.Files) (config.Files, error) { return nil, errors.New("boom") }),
		"wrong layout": twoSteps(func(f config.Files) (config.Files, error) {
			f["board.yaml"] = []byte("half done\n")
			return f, nil // forgot to bump the layout
		}),
		"commit fails": twoSteps(nil),
	}
	for name, m := range failures {
		dir := eval.Repo(t, "Alice")
		if _, err := Init(ctx, dir); err != nil {
			t.Fatal(err)
		}
		if name == "commit fails" {
			// A commit-msg hook that rejects only the second step's commit.
			hook := filepath.Join(dir, ".git", "hooks", "commit-msg")
			os.WriteFile(hook, []byte("#!/bin/sh\ngrep -q 'layout "+itoa(config.Layout+2)+"' \"$1\" && exit 1\nexit 0\n"), 0o755)
		}
		res, err := initWith(ctx, dir, m)
		if err == nil || !strings.Contains(err.Error(), "nothing was changed for this step") {
			t.Fatalf("%s: got %v", name, err)
		}
		if res.Layout != config.Layout+1 || len(res.Commits) != 1 {
			t.Fatalf("%s: %+v", name, res)
		}
		if eval.Git(t, dir, "rev-parse", "HEAD") != res.Commits[0].SHA {
			t.Fatalf("%s: HEAD moved past the last good step", name)
		}
		if b := readMint(t, dir)["board.yaml"]; b != "# added at layout "+itoa(config.Layout+1)+"\n" {
			t.Fatalf("%s: board.yaml is %q, want the first step's content", name, b)
		}
		assertClean(t, dir)
	}
}

func TestOpenChecksLayoutFirst(t *testing.T) {
	eval.Rule(t, "E-NF-02", "E-CLI-02")
	dir := eval.Repo(t, "Alice")
	if _, err := Open(ctx, dir); !errors.Is(err, config.ErrNotSetUp) || !errors.Is(err, ErrConfig) {
		t.Fatalf("not set up: %v", err)
	}
	if _, err := Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, ".mint", "config.yaml"), []byte("layout: 9\nbackend: local\n"), 0o644)
	if _, err := Open(ctx, dir); !errors.Is(err, config.ErrTooNew) || !strings.Contains(err.Error(), "upgrade mint") {
		t.Fatalf("newer layout: %v", err)
	}
	os.WriteFile(filepath.Join(dir, ".mint", "config.yaml"), []byte("layout: "+itoa(config.Layout)+"\nbackend: github\n"), 0o644)
	if _, err := Open(ctx, dir); !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "set backend: local") {
		t.Fatalf("github backend: %v", err)
	}
}

// TestOpenChecksAgentNames: an agent's name becomes its email, so one that
// does not fit is refused like any other bad config (R-AGT-14).
func TestOpenChecksAgentNames(t *testing.T) {
	eval.Rule(t, "E-MODE-03")
	dir := eval.Repo(t, "Alice")
	if _, err := Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, ".mint", "reviewer.md"), []byte("Review this.\n"), 0o644)
	for name, ok := range map[string]bool{"reviewer-2": true, "Re Viewer": false} {
		os.WriteFile(filepath.Join(dir, ".mint", config.AgentsFile), []byte("agents:\n  - {name: "+name+
			", role: reviewer, version: v1, model: m, prompt: reviewer.md, max_minutes: 1}\n"), 0o644)
		_, err := Open(ctx, dir)
		if ok && err != nil || !ok && (!errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "agents.yaml")) {
			t.Errorf("agent %q: %v, want accepted: %v", name, err, ok)
		}
	}
}

func TestInitIgnoresLogFiles(t *testing.T) {
	eval.Rule(t, "E-CLI-04", "E-CORE-01")
	dir := eval.Repo(t, "Alice")
	os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("node_modules"), 0o644)
	eval.Git(t, dir, "add", ".gitignore")
	eval.Git(t, dir, "commit", "-qm", "chore: ignore node_modules")

	res, err := Init(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Commits) != 2 {
		t.Fatalf("want a setup commit and an ignore commit, got %+v", res.Commits)
	}
	b, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if want := "node_modules\n# mint log files (R-CLI-10)\nmint.log\nmint.test.log\n"; string(b) != want {
		t.Fatalf(".gitignore is %q, want %q", b, want)
	}
	if files := eval.Git(t, dir, "show", "--name-only", "--format=", "HEAD"); files != ".gitignore" {
		t.Fatalf("ignore commit touches %q", files)
	}
	if err := core.CheckCommitMessage(eval.Git(t, dir, "log", "-1", "--format=%B")); err != nil {
		t.Fatalf("ignore commit: %v", err)
	}
	assertClean(t, dir)

	if res, err := Init(ctx, dir); err != nil || len(res.Commits) != 0 {
		t.Fatalf("second init: %+v %v", res, err)
	}

	dirty := eval.Repo(t, "Alice")
	os.WriteFile(filepath.Join(dirty, ".gitignore"), []byte("tmp/\n"), 0o644)
	_, err = Init(ctx, dirty)
	if err == nil || !strings.Contains(err.Error(), ".gitignore has uncommitted changes") || !strings.Contains(err.Error(), "commit or stash") {
		t.Fatalf("init with an uncommitted .gitignore: %v", err)
	}
}

// TestInitMigratesLayout1Fixture: mint init on a repository set up by a
// layout 1 mint migrates it in one Conventional Commit (R-NF-06).
func TestInitMigratesLayout1Fixture(t *testing.T) {
	eval.Rule(t, "E-NF-02")
	dir := eval.Repo(t, "Alice")
	os.MkdirAll(filepath.Join(dir, ".mint"), 0o755)
	for _, n := range []string{config.ConfigFile, config.PolicyFile, config.LabelsFile} {
		data, err := os.ReadFile(filepath.Join("..", "config", "testdata", "layout1", n))
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, ".mint", n), data, 0o644)
	}
	eval.Git(t, dir, "add", ".mint")
	eval.Git(t, dir, "commit", "-qm", "chore(mint): set up mint with layout 1")
	if _, err := Open(ctx, dir); !errors.Is(err, config.ErrTooOld) {
		t.Fatalf("layout 1 before migrating: %v, want too old", err)
	}
	res, err := Init(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if res.From != 1 || res.Layout != config.Layout || len(res.Commits) < config.Layout-1 {
		t.Fatalf("%+v", res)
	}
	if err := core.CheckCommitMessage(res.Commits[0].Message); err != nil {
		t.Error(err)
	}
	if _, err := Open(ctx, dir); err != nil {
		t.Fatalf("after migrating: %v", err)
	}
	if !strings.Contains(readMint(t, dir)[config.PolicyFile], "critical_areas:") {
		t.Error("policy.yaml has no critical areas after migrating")
	}
}
