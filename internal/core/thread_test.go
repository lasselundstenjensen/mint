package core

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// reviewedWithComments returns a PR on which bob left one review with two
// line comments, and that review's ID:
//
//	alice opens the PR ── bob reviews ─┬─ comment 1: a.go line 1 "Why?"
//	                                   └─ comment 2: a.go line 2 "Typo."
func reviewedWithComments(t *testing.T) (recs []Record, review string) {
	t.Helper()
	recs = openPR(t)
	diff, err := ParseDiff("diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -0,0 +1,2 @@\n+one\n+two\n")
	if err != nil {
		t.Fatal(err)
	}
	at := t0.Add(time.Minute)
	r, err := replay(t, recs).ReviewWithComments(id(t, at), at, bob, Comment, "", []LineComment{
		{Path: "a.go", StartLine: 1, EndLine: 1, Body: "Why?"},
		{Path: "a.go", StartLine: 2, EndLine: 2, Body: "Typo."},
	}, diff)
	if err != nil {
		t.Fatal(err)
	}
	return append(recs, r), r.ID
}

// TestThread follows one thread; the other comment's thread never changes:
//
//	step            replies   resolved by
//	-------------   -------   -----------
//	alice replies      1      -
//	alice resolves     1      alice
//	bob replies        2      alice   (a reply does not reopen)
//	bob reopens        2      -
func TestThread(t *testing.T) {
	eval.Rule(t, "E-CORE-04")
	recs, review := reviewedWithComments(t)
	at := t0.Add(time.Hour)
	steps := []struct {
		name     string
		change   func(p *PR, id string) (Record, error)
		replies  int
		resolved string
	}{
		{"alice replies", func(p *PR, id string) (Record, error) { return p.Reply(id, at, alice, review, 1, "Because.") }, 1, ""},
		{"alice resolves", func(p *PR, id string) (Record, error) { return p.ResolveThread(id, at, alice, review, 1) }, 1, "Alice"},
		{"bob replies", func(p *PR, id string) (Record, error) { return p.Reply(id, at, bob, review, 1, "Not so sure.") }, 2, "Alice"},
		{"bob reopens", func(p *PR, id string) (Record, error) { return p.ReopenThread(id, at, bob, review, 1) }, 2, ""},
	}
	for _, s := range steps {
		at = at.Add(time.Minute)
		r, err := s.change(replay(t, recs), id(t, at))
		if err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		data, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		eval.ValidateJSON(t, "record", data)
		recs = append(recs, r)

		threads := replay(t, recs).Reviews[0].Threads
		resolved := ""
		if by := threads[0].ResolvedBy; by != nil {
			resolved = by.Name
		}
		if len(threads[0].Replies) != s.replies || resolved != s.resolved {
			t.Errorf("%s: %d replies, resolved by %q; want %d and %q", s.name, len(threads[0].Replies), resolved, s.replies, s.resolved)
		}
		if len(threads[1].Replies) != 0 || threads[1].ResolvedBy != nil {
			t.Errorf("%s: the other thread changed: %+v", s.name, threads[1])
		}
	}
	last := replay(t, recs).Reviews[0].Threads[0].Replies[1]
	if last.Author != bob || last.Body != "Not so sure." || last.ID != recs[4].ID {
		t.Errorf("last reply: %+v", last)
	}
}

// TestThreadAcrossClones: people work in their own clones, and syncing
// gives every clone the union of the records. Each record names the git
// identity that made it, so both clones end up with the same thread, and
// know who did what:
//
//	Alice's clone               Bob's clone
//	-----------------------     --------------------------
//	10:01 replies "Because."    10:02 resolves the thread
//	10:03 resolves the thread
//	         └────────── sync ─────────┘
//	reply by Alice, resolved by Bob (the first to do so)
func TestThreadAcrossClones(t *testing.T) {
	shared, review := reviewedWithComments(t)
	at := func(minute int) time.Time { return t0.Add(time.Hour + time.Duration(minute)*time.Minute) }
	must := func(r Record, err error) Record {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	reply := must(replay(t, shared).Reply(id(t, at(1)), at(1), alice, review, 1, "Because."))
	byBob := must(replay(t, shared).ResolveThread(id(t, at(2)), at(2), bob, review, 1))
	byAlice := must(replay(t, append(shared[:len(shared):len(shared)], reply)).ResolveThread(id(t, at(3)), at(3), alice, review, 1))

	for name, synced := range map[string][]Record{
		"Alice's clone": append(shared[:len(shared):len(shared)], reply, byAlice, byBob),
		"Bob's clone":   append(shared[:len(shared):len(shared)], byBob, reply, byAlice),
	} {
		th := replay(t, synced).Reviews[0].Threads[0]
		if len(th.Replies) != 1 || th.Replies[0].Author != alice || th.ResolvedBy == nil || *th.ResolvedBy != bob {
			t.Errorf("%s: %+v, want a reply by Alice, resolved by Bob", name, th)
		}
	}
}

func TestThreadRefusals(t *testing.T) {
	recs, review := reviewedWithComments(t)
	at := t0.Add(time.Hour)
	p := replay(t, recs)
	closed, err := p.Act(id(t, at), at, alice, ActionClose)
	if err != nil {
		t.Fatal(err)
	}
	onClosed := replay(t, append(recs[:len(recs):len(recs)], closed))
	resolve, err := p.ResolveThread(id(t, at), at, alice, review, 1)
	if err != nil {
		t.Fatal(err)
	}
	onResolved := replay(t, append(recs[:len(recs):len(recs)], resolve))

	cases := map[string]struct {
		change func() (Record, error)
		want   error
	}{
		"unknown review":    {func() (Record, error) { return p.Reply("x", at, alice, "nope", 1, "Hi.") }, ErrNotFound},
		"comment 0":         {func() (Record, error) { return p.Reply("x", at, alice, review, 0, "Hi.") }, ErrNotFound},
		"comment 3 of 2":    {func() (Record, error) { return p.Reply("x", at, alice, review, 3, "Hi.") }, ErrNotFound},
		"empty reply":       {func() (Record, error) { return p.Reply("x", at, alice, review, 1, " \n") }, ErrRule},
		"other repository":  {func() (Record, error) { return p.Reply("x", at, alice, review, 1, "See acme/app#4.") }, ErrRule},
		"reply when closed": {func() (Record, error) { return onClosed.Reply("x", at, alice, review, 1, "Hi.") }, ErrRule},
		"already resolved":  {func() (Record, error) { return onResolved.ResolveThread("x", at, bob, review, 1) }, ErrRule},
		"reopen when open":  {func() (Record, error) { return p.ReopenThread("x", at, bob, review, 1) }, ErrRule},
		"resolve on closed": {func() (Record, error) { return onClosed.ResolveThread("x", at, bob, review, 1) }, ErrRule},
	}
	for name, c := range cases {
		if _, err := c.change(); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
}
