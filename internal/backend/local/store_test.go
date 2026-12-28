package local

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lasselundstenjensen/mint/internal/core"
	"github.com/lasselundstenjensen/mint/internal/eval"
	"github.com/lasselundstenjensen/mint/internal/git"
)

// newRepo makes a throwaway repository with main and feat/x.
func newRepo(t *testing.T) (*Store, *git.Git) {
	t.Helper()
	dir := t.TempDir()
	g := &git.Git{Dir: dir}
	ctx := context.Background()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.name", "Alice"},
		{"config", "user.email", "alice@example.com"},
		{"commit", "-q", "--allow-empty", "-m", "chore: init"},
		{"checkout", "-q", "-b", "feat/x"},
		{"commit", "-q", "--allow-empty", "-m", "feat: x"},
	} {
		if _, err := g.Run(ctx, "", args...); err != nil {
			t.Fatal(err)
		}
	}
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	return s, g
}

func opened(t *testing.T) core.Record {
	t.Helper()
	now := time.Now().UTC()
	id, _ := core.NewID(now)
	r, err := core.Open(id, now, core.Actor{Name: "Alice", Email: "alice@example.com", Kind: core.Human},
		core.Opened{Title: "feat: x", SourceBranch: "feat/x", TargetBranch: "main"}, core.Revision{Base: "b", Head: "h"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAppendAndRead(t *testing.T) {
	ctx := context.Background()
	s, g := newRepo(t)
	r := opened(t)
	if err := s.Append(ctx, core.KindPR, r.PR, r); err != nil {
		t.Fatal(err)
	}
	if err := s.Append(ctx, core.KindPR, r.PR, r); err == nil {
		t.Fatal("opening the same PR twice must fail")
	}
	ids, err := s.List(ctx, core.KindPR)
	if err != nil || len(ids) != 1 || ids[0] != r.PR {
		t.Fatalf("list: %v %v", ids, err)
	}
	recs, err := s.Records(ctx, core.KindPR, r.PR)
	if err != nil || len(recs) != 1 || recs[0].Opened.Title != "feat: x" {
		t.Fatalf("records: %+v %v", recs, err)
	}

	// Records are readable with plain git (R-CORE-03).
	out, err := g.Run(ctx, "", "show", RefPrefix+r.PR+":records/"+r.ID+".json")
	if err != nil || !strings.Contains(out, `"type": "pr.opened"`) {
		t.Fatalf("git show: %s %v", out, err)
	}
	// Record commits are Conventional Commits (R-CORE-06) and the branch is untouched.
	msg, _ := g.Run(ctx, "", "log", "-1", "--format=%s", RefPrefix+r.PR)
	if !strings.HasPrefix(msg, "chore(pr): open ") {
		t.Fatalf("commit message %q", msg)
	}
	if out, _ := g.Run(ctx, "", "status", "--porcelain"); out != "" {
		t.Fatalf("working tree changed: %s", out)
	}
	if _, err := s.Records(ctx, core.KindPR, "01ZZZZZZZZZZZZZZZZZZZZZZZZ"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing PR: %v", err)
	}
}

func TestConcurrentAppendsKeepEveryRecord(t *testing.T) { // R-PR-07, in one clone
	ctx := context.Background()
	s, g := newRepo(t)
	r := opened(t)
	if err := s.Append(ctx, core.KindPR, r.PR, r); err != nil {
		t.Fatal(err)
	}
	p, _ := core.Replay([]core.Record{r}, core.Policy{RequiredApprovals: 1})
	const n = 8
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			now := time.Now().UTC()
			id, _ := core.NewID(now)
			rec, err := p.SubmitReview(id, now, core.Actor{Name: "Bob", Email: "bob@example.com", Kind: core.Human}, core.Comment, "c")
			if err == nil {
				err = s.Append(ctx, core.KindPR, r.PR, rec)
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	recs, _ := s.Records(ctx, core.KindPR, r.PR)
	if len(recs) != n+1 {
		t.Fatalf("got %d records, want %d", len(recs), n+1)
	}
	if out, err := exec.Command("git", "-C", g.Dir, "fsck", "--no-progress").CombinedOutput(); err != nil {
		t.Fatalf("fsck: %s", out)
	}
}

func TestInitConfiguresRefspecs(t *testing.T) {
	ctx := context.Background()
	s, g := newRepo(t)
	g.Run(ctx, "", "remote", "add", "origin", t.TempDir())
	for i := 0; i < 2; i++ { // idempotent
		if _, err := s.Init(ctx); err != nil {
			t.Fatal(err)
		}
	}
	fetch, _ := g.Run(ctx, "", "config", "--get-all", "remote.origin.fetch")
	push, _ := g.Run(ctx, "", "config", "--get-all", "remote.origin.push")
	for _, spec := range []string{"refs/mint/*:refs/mint/*", "^refs/mint/lock/*"} {
		if strings.Count(fetch, spec) != 1 || strings.Count(push, spec) != 1 {
			t.Fatalf("%s: fetch %q push %q", spec, fetch, push)
		}
	}
}

func TestReadFile(t *testing.T) {
	s, g := newRepo(t)
	ctx := context.Background()
	if err := os.WriteFile(filepath.Join(g.Dir, "a.txt"), []byte("content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "a.txt"}, {"commit", "-qm", "feat: add a.txt"}} {
		if _, err := g.Run(ctx, "", args...); err != nil {
			t.Fatal(err)
		}
	}
	if data, err := s.ReadFile(ctx, "feat/x", "a.txt"); err != nil || string(data) != "content\n" {
		t.Errorf("a.txt on feat/x: %q %v", data, err)
	}
	if _, err := s.ReadFile(ctx, "main", "a.txt"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("a.txt on main: %v, want ErrNotFound", err)
	}
}

// TestPatchIDs: rebasing onto a moved target keeps each commit's patch-id
// and the combined one; changing content during the rebase does not
// (R-MRG-06).
//
//	main:   init ── m1 (adds other.txt)
//	          \
//	feat/x:    x ── c1 (a.txt = 1) ── c2 (a.txt = 2)
//
//	rebased:   main ── c1' ── c2'           same patch-ids as c1, c2
//	edited:    main ── c1' ── c2'' (a.txt = 3)   c2'' differs
func TestPatchIDs(t *testing.T) {
	eval.Rule(t, "E-MRG-05")
	s, g := newRepo(t)
	ctx := context.Background()
	run := func(args ...string) string {
		t.Helper()
		out, err := g.Run(ctx, "", args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(g.Dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", "1\n")
	run("add", "a.txt")
	run("commit", "-qm", "feat: c1")
	write("a.txt", "2\n")
	run("commit", "-qam", "feat: c2")
	reviewed := run("rev-parse", "HEAD")
	run("checkout", "-q", "main")
	write("other.txt", "m\n")
	run("add", "other.txt")
	run("commit", "-qm", "feat: m1")
	run("checkout", "-q", "-b", "rebased", reviewed)
	run("rebase", "-q", "main")
	rebased := run("rev-parse", "HEAD")
	write("a.txt", "3\n")
	run("commit", "-q", "--amend", "-am", "feat: c2")
	edited := run("rev-parse", "HEAD")

	ids := func(base, head string) []string {
		t.Helper()
		got, err := s.PatchIDs(ctx, base, head)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	want := ids(reviewed+"~3", reviewed) // x (empty), c1, c2
	if len(want) != 3 || want[0] != "" || want[1] == "" || want[2] == "" || want[1] == want[2] {
		t.Fatalf("reviewed patch-ids: %q", want)
	}
	want = want[1:]
	if got := ids("main", rebased); !core.PatchEquivalent(want, got[1:]) {
		t.Errorf("rebased: %q, want %q", got, want)
	}
	if got := ids("main", edited); core.PatchEquivalent(want, got[1:]) {
		t.Errorf("edited during rebase but still equivalent: %q", got)
	}

	combined := func(from, to string) string {
		t.Helper()
		id, err := s.CombinedPatchID(ctx, from, to)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	if a, b := combined(reviewed+"~3", reviewed), combined("main", rebased); a == "" || a != b {
		t.Errorf("combined patch-id changed by rebase: %q vs %q", a, b)
	}
	if a, b := combined("main", rebased), combined("main", edited); a == b {
		t.Error("combined patch-id did not change with content")
	}
}

// TestRecordsOfAll: every item's records in one call match what Records
// returns item by item, including items with several record commits.
//
//	refs/mint/pr/A ── opened ── approved      All: {A: [opened approved],
//	refs/mint/pr/B ── opened                        B: [opened]}
func TestRecordsOfAll(t *testing.T) {
	ctx := context.Background()
	s, _ := newRepo(t)
	if all, err := s.RecordsOfAll(ctx, core.KindPR); err != nil || len(all) != 0 {
		t.Fatalf("no PRs yet: %v %v", all, err)
	}
	a, b := opened(t), opened(t)
	for _, r := range []core.Record{a, b} {
		if err := s.Append(ctx, core.KindPR, r.PR, r); err != nil {
			t.Fatal(err)
		}
	}
	recs, _ := s.Records(ctx, core.KindPR, a.PR)
	p, err := core.Replay(recs, core.Policy{RequiredApprovals: 1})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	rid, _ := core.NewID(now)
	approved, err := p.SubmitReview(rid, now, core.Actor{Name: "Bob", Email: "bob@example.com", Kind: core.Human}, core.Approve, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Append(ctx, core.KindPR, a.PR, approved); err != nil {
		t.Fatal(err)
	}

	all, err := s.RecordsOfAll(ctx, core.KindPR)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("items: %d, want 2", len(all))
	}
	for _, id := range []string{a.PR, b.PR} {
		one, err := s.Records(ctx, core.KindPR, id)
		if err != nil {
			t.Fatal(err)
		}
		if len(all[id]) != len(one) {
			t.Fatalf("%s: %d records, want %d", id, len(all[id]), len(one))
		}
		for i := range one {
			if all[id][i].ID != one[i].ID || all[id][i].Type != one[i].Type {
				t.Errorf("%s record %d: %s %s, want %s %s", id, i, all[id][i].ID, all[id][i].Type, one[i].ID, one[i].Type)
			}
		}
	}
	if issues, err := s.RecordsOfAll(ctx, core.KindIssue); err != nil || len(issues) != 0 {
		t.Errorf("issues: %v %v, want none", issues, err)
	}
}

// withRemote makes a repository with one PR record and an empty bare
// remote "origin".
func withRemote(t *testing.T) (s *Store, g, remote *git.Git, r core.Record) {
	t.Helper()
	ctx := context.Background()
	s, g = newRepo(t)
	remote = &git.Git{Dir: t.TempDir()}
	for _, args := range [][]string{{"init", "-q", "--bare"}} {
		if _, err := remote.Run(ctx, "", args...); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := g.Run(ctx, "", "remote", "add", "origin", remote.Dir); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Init(ctx); err != nil {
		t.Fatal(err)
	}
	r = opened(t)
	if err := s.Append(ctx, core.KindPR, r.PR, r); err != nil {
		t.Fatal(err)
	}
	return s, g, remote, r
}

// TestLocksStayLocal: landing locks under refs/mint/lock/ never leave the
// clone, by plain git push and fetch or by sync, while records do
// (ADR 0010: landing moves the local target only).
//
//	clone                          remote
//	refs/mint/pr/<id>    ──push──► refs/mint/pr/<id>
//	refs/mint/lock/main  ──✗
//	                     ◄──✗───── refs/mint/lock/main   (another clone's)
func TestLocksStayLocal(t *testing.T) {
	ctx := context.Background()
	s, g, remote, r := withRemote(t)
	lock := func(repo *git.Git) {
		t.Helper()
		blob, err := repo.Run(ctx, "holder x\n", "hash-object", "-w", "--stdin")
		if err == nil {
			_, err = repo.Run(ctx, "", "update-ref", "refs/mint/lock/main", blob)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	refs := func(repo *git.Git) string {
		t.Helper()
		out, err := repo.Run(ctx, "", "for-each-ref", "--format=%(refname)", "refs/mint/")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	lock(g)
	if _, err := g.Run(ctx, "", "push", "-q", "origin"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Sync(ctx, "origin"); err != nil {
		t.Fatal(err)
	}
	if got := refs(remote); !strings.Contains(got, RefPrefix+r.PR) || strings.Contains(got, "refs/mint/lock/") {
		t.Fatalf("remote refs after push and sync:\n%s", got)
	}

	if _, err := g.Run(ctx, "", "update-ref", "-d", "refs/mint/lock/main"); err != nil {
		t.Fatal(err)
	}
	lock(remote)
	if _, err := g.Run(ctx, "", "fetch", "-q", "origin"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Sync(ctx, "origin"); err != nil {
		t.Fatal(err)
	}
	if got := refs(g); strings.Contains(got, "refs/mint/lock/") {
		t.Fatalf("remote lock fetched:\n%s", got)
	}
}

// TestSyncReportsRefusedPush: a remote that refuses every push is an error
// after three tries, not a sync that looks fine.
//
//	push -> refused -> fetch, merge, push -> refused -> ... -> error
func TestSyncReportsRefusedPush(t *testing.T) {
	ctx := context.Background()
	s, _, remote, _ := withRemote(t)
	tries := filepath.Join(t.TempDir(), "tries")
	hook := "#!/bin/sh\necho x >> '" + tries + "'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(remote.Dir, "hooks", "pre-receive"), []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if res, err := s.Sync(ctx, "origin"); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("sync against a refusing remote: %+v, %v", res, err)
	}
	if got, _ := os.ReadFile(tries); strings.Count(string(got), "x") != 3 {
		t.Fatalf("tried %d times, want 3", strings.Count(string(got), "x"))
	}
}
