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
	if strings.Count(fetch, "refs/mint/*:refs/mint/*") != 1 || strings.Count(push, "refs/mint/*:refs/mint/*") != 1 {
		t.Fatalf("fetch %q push %q", fetch, push)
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
