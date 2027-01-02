package local

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/core"
	"github.com/lasselundstenjensen/mint/internal/eval"
	"github.com/lasselundstenjensen/mint/internal/git"
)

var mint = core.Actor{Name: "mint", Email: "mint@agents.mint.invalid", Kind: core.Agent}

// TestRebase: a PR's commits are replayed onto the moved target without
// touching the working tree. Each keeps its author, gets mint as committer
// and the message the caller builds, and carries the same patch (R-MRG-03,
// R-MRG-09, ADR 0010).
//
//	main:   init ── m1 (other.txt)
//	          \
//	feat/x:    x ── c1 (a.txt = 1) ── c2 (a.txt = 2)
//
//	result: m1 ── x' ── c1' ── c2'      HEAD, index and files unchanged
func TestRebase(t *testing.T) {
	eval.Rule(t, "E-MRG-08")
	s, g := newRepo(t)
	ctx := context.Background()
	run := gitRunner(t, g)
	write := fileWriter(t, g)
	write("a.txt", "1\n")
	run("add", "a.txt")
	run("commit", "-qm", "feat: c1")
	write("a.txt", "2\n")
	run("commit", "-qam", "feat: c2\n\nSecond step.")
	head := run("rev-parse", "HEAD")
	base := run("merge-base", "main", head)
	run("checkout", "-q", "main")
	write("other.txt", "m\n")
	run("add", "other.txt")
	run("commit", "-qm", "feat: m1")
	onto := run("rev-parse", "main")
	run("checkout", "-q", "feat/x")
	write("scratch.txt", "untracked\n")

	got, err := s.Rebase(ctx, core.Rebase{Base: base, Head: head, Onto: onto, Committer: mint,
		Message: func(msg, _ string) string { return msg + "\nMint-PR: P1\n" }})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("rebased %d commits, want 3", len(got))
	}
	if parent := run("rev-parse", got[0]+"^"); parent != onto {
		t.Errorf("first commit's parent %s, want the target tip %s", parent, onto)
	}
	if run("rev-parse", got[2]+"^^") != got[0] {
		t.Error("rebased commits are not one chain")
	}
	if a := run("show", got[2]+":a.txt"); a != "2" {
		t.Errorf("a.txt = %q, want 2", a)
	}
	if o := run("show", got[2]+":other.txt"); o != "m" {
		t.Errorf("other.txt = %q, want the target's change", o)
	}
	last := run("show", "-s", "--format=%an <%ae>|%aI|%cn <%ce>|%B", got[2])
	orig := run("show", "-s", "--format=%an <%ae>|%aI|", head)
	if !strings.HasPrefix(last, orig+"mint <mint@agents.mint.invalid>|feat: c2\n\nSecond step.\n\nMint-PR: P1") {
		t.Errorf("rebased commit: %q, want author and date of %q, mint as committer, built message", last, orig)
	}
	for i, c := range strings.Fields(run("rev-list", "--reverse", base+".."+head)) {
		if run("diff", c+"^", c) != run("diff", got[i]+"^", got[i]) {
			t.Errorf("commit %d changed its patch", i+1)
		}
	}
	if run("rev-parse", "HEAD") != head || run("status", "--porcelain") != "?? scratch.txt" {
		t.Error("rebase touched HEAD, the index or the working tree")
	}
}

// TestRebaseConflict: a commit that does not apply cleanly stops the
// rebase with a conflict naming the file; nothing is resolved.
func TestRebaseConflict(t *testing.T) {
	eval.Rule(t, "E-MRG-07")
	s, g := newRepo(t)
	ctx := context.Background()
	run := gitRunner(t, g)
	write := fileWriter(t, g)
	write("a.txt", "feature\n")
	run("add", "a.txt")
	run("commit", "-qm", "feat: c1")
	head := run("rev-parse", "HEAD")
	base := run("merge-base", "main", head)
	run("checkout", "-q", "main")
	write("a.txt", "main\n")
	run("add", "a.txt")
	run("commit", "-qm", "feat: m1")

	_, err := s.Rebase(ctx, core.Rebase{Base: base, Head: head, Onto: run("rev-parse", "main"), Committer: mint,
		Message: func(msg, _ string) string { return msg }})
	if !errors.Is(err, core.ErrConflict) || !strings.Contains(err.Error(), "a.txt") {
		t.Fatalf("err = %v, want a conflict in a.txt", err)
	}
}

func gitRunner(t *testing.T, g *git.Git) func(args ...string) string {
	return func(args ...string) string {
		t.Helper()
		out, err := g.Run(context.Background(), "", args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
}

func fileWriter(t *testing.T, g *git.Git) func(name, content string) {
	return func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(g.Dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestSquash: a PR's commits land as one commit on the moved target with
// the combined change, the given author and message, and mint as
// committer (R-MRG-03, R-MRG-09). A conflict stops it like a rebase.
//
//	main:   init ── m1 (other.txt)
//	          \
//	feat/x:    x ── c1 (a.txt = 1) ── c2 (a.txt = 2)
//
//	result: m1 ── S (a.txt = 2)        one commit, HEAD and files unchanged
func TestSquash(t *testing.T) {
	eval.Rule(t, "E-MRG-08")
	s, g := newRepo(t)
	ctx := context.Background()
	run := gitRunner(t, g)
	write := fileWriter(t, g)
	write("a.txt", "1\n")
	run("add", "a.txt")
	run("commit", "-qm", "feat: c1")
	write("a.txt", "2\n")
	run("commit", "-qam", "feat: c2")
	head := run("rev-parse", "HEAD")
	base := run("merge-base", "main", head)
	run("checkout", "-q", "main")
	write("other.txt", "m\n")
	run("add", "other.txt")
	run("commit", "-qm", "feat: m1")
	onto := run("rev-parse", "main")
	run("checkout", "-q", "feat/x")

	bob := core.Actor{Name: "Bob", Email: "bob@example.com", Kind: core.Human}
	got, err := s.Squash(ctx, core.Squash{Base: base, Head: head, Onto: onto, Author: bob, Committer: mint,
		Message: "feat: add a\n\nMint-PR: P1\n"})
	if err != nil {
		t.Fatal(err)
	}
	if parent := run("rev-parse", got+"^"); parent != onto {
		t.Errorf("parent %s, want the target tip %s", parent, onto)
	}
	if run("show", got+":a.txt") != "2" || run("show", got+":other.txt") != "m" {
		t.Error("squashed tree lacks the PR's or the target's change")
	}
	if c := run("show", "-s", "--format=%an <%ae>|%cn <%ce>|%B", got); c != "Bob <bob@example.com>|mint <mint@agents.mint.invalid>|feat: add a\n\nMint-PR: P1" {
		t.Errorf("squashed commit: %q", c)
	}
	if run("diff", base, head) != run("diff", onto, got) {
		t.Error("squash changed the combined patch")
	}
	if run("rev-parse", "HEAD") != head || run("status", "--porcelain") != "" {
		t.Error("squash touched HEAD, the index or the working tree")
	}

	run("checkout", "-q", "main")
	write("a.txt", "main\n")
	run("add", "a.txt")
	run("commit", "-qm", "feat: m2")
	_, err = s.Squash(ctx, core.Squash{Base: base, Head: head, Onto: run("rev-parse", "main"), Author: bob, Committer: mint, Message: "feat: add a\n"})
	if !errors.Is(err, core.ErrConflict) || !strings.Contains(err.Error(), "a.txt") {
		t.Errorf("err = %v, want a conflict in a.txt", err)
	}
}
