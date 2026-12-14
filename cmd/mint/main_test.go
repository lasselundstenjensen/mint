package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s", args, out)
	}
	return strings.TrimSpace(string(out))
}

func mint(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(context.Background(), append(args, "-C", dir), &out, &errb)
	return out.String() + errb.String(), code
}

func mintJSON(t *testing.T, dir string, v any, args ...string) {
	t.Helper()
	out, code := mint(t, dir, append(args, "--json")...)
	if code != 0 {
		t.Fatalf("mint %v: exit %d: %s", args, code, out)
	}
	if err := json.Unmarshal([]byte(out), v); err != nil {
		t.Fatalf("mint %v: bad json: %v\n%s", args, err, out)
	}
}

func setIdentity(t *testing.T, dir, name string) {
	git(t, dir, "config", "user.name", name)
	git(t, dir, "config", "user.email", strings.ToLower(name)+"@example.com")
}

// TestReviewLoopAcrossClones runs the whole skeleton loop: Alice opens a PR,
// Bob requests changes from his own clone, Alice pushes a fix and records a
// revision, Bob approves. Records travel only through a bare git remote.
func TestReviewLoopAcrossClones(t *testing.T) {
	remote, alice, bob := t.TempDir(), t.TempDir(), t.TempDir()
	git(t, remote, "init", "-q", "--bare", "-b", "main")
	git(t, alice, "init", "-q", "-b", "main")
	setIdentity(t, alice, "Alice")
	git(t, alice, "remote", "add", "origin", remote)
	git(t, alice, "commit", "-q", "--allow-empty", "-m", "chore: init")
	git(t, alice, "push", "-q", "origin", "main")

	if out, code := mint(t, alice, "init"); code != 0 {
		t.Fatalf("init: %s", out)
	}
	git(t, alice, "checkout", "-q", "-b", "feat/greet")
	git(t, alice, "commit", "-q", "--allow-empty", "-m", "feat: greet")
	git(t, alice, "push", "-q", "origin", "feat/greet")

	var pr struct {
		ID, State string
		Revision  int
		Reviews   []struct {
			Verdict string
			Current bool
		}
		Timeline []struct{ Type string }
	}
	mintJSON(t, alice, &pr, "pr", "open", "-t", "feat: greet", "-m", "Says hello.")
	if pr.State != "open" || pr.Revision != 1 {
		t.Fatalf("opened: %+v", pr)
	}
	short := pr.ID[len(pr.ID)-8:]
	git(t, alice, "push", "-q") // pushes refs/mint/* via the configured refspec

	// Bob clones, sets up mint and fetches the records.
	git(t, bob, "clone", "-q", remote, ".")
	setIdentity(t, bob, "Bob")
	mint(t, bob, "init")
	git(t, bob, "fetch", "-q")
	mintJSON(t, bob, &pr, "review", short, "--request-changes", "-m", "Say goodbye too.")
	if pr.State != "changes-requested" {
		t.Fatalf("after request-changes: %s", pr.State)
	}
	git(t, bob, "push", "-q", "origin", "refs/mint/*:refs/mint/*")

	// Alice fetches the review, fixes, records revision 2.
	git(t, alice, "fetch", "-q")
	git(t, alice, "commit", "-q", "--allow-empty", "-m", "feat: say goodbye")
	git(t, alice, "push", "-q", "origin", "feat/greet")
	if out, code := mint(t, alice, "review", short, "--comment", "-m", "done"); code == 0 || !strings.Contains(out, "mint pr update") {
		t.Fatalf("reviewing a stale revision must fail with a hint: %d %s", code, out)
	}
	mintJSON(t, alice, &pr, "pr", "update", short)
	if pr.State != "open" || pr.Revision != 2 {
		t.Fatalf("after update: %+v", pr)
	}
	if out, code := mint(t, alice, "review", short, "--approve"); code != 1 || !strings.Contains(out, "own PR") {
		t.Fatalf("self-approval must be refused: %d %s", code, out)
	}
	git(t, alice, "push", "-q", "origin", "refs/mint/*:refs/mint/*")

	// Bob approves revision 2.
	git(t, bob, "fetch", "-q")
	mintJSON(t, bob, &pr, "review", short, "--approve")
	if pr.State != "approved" || len(pr.Reviews) != 2 || pr.Reviews[0].Current || !pr.Reviews[1].Current {
		t.Fatalf("after approve: %+v", pr)
	}
	if len(pr.Timeline) != 4 {
		t.Fatalf("timeline: %+v", pr.Timeline)
	}

	var list []struct{ ID, State string }
	mintJSON(t, bob, &list, "pr", "list", "--state", "approved")
	if len(list) != 1 || list[0].ID != pr.ID {
		t.Fatalf("list: %+v", list)
	}
	if out, _ := mint(t, bob, "pr", "show", short); !strings.Contains(out, "Say goodbye too.") || !strings.Contains(out, "(outdated)") {
		t.Fatalf("show:\n%s", out)
	}
}

func TestErrorsAreActionable(t *testing.T) { // R-CLI-03
	dir := t.TempDir()
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"pr", "list"}, "not a git repository"},
		{[]string{"pr", "open"}, "-t TITLE"},
		{[]string{"review", "X"}, "--approve"},
		{[]string{"frobnicate"}, "mint --help"},
	}
	for _, c := range cases {
		out, code := mint(t, dir, c.args...)
		if code == 0 || !strings.Contains(out, c.want) {
			t.Errorf("mint %v: exit %d, output %q, want it to mention %q", c.args, code, out, c.want)
		}
	}
}
