package core

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// prIn returns the records of a PR in the given state.
func prIn(t *testing.T, s State) []Record {
	t.Helper()
	recs := openPR(t)
	at := t0
	add := func(f func(p *PR, rid string) (Record, error)) {
		t.Helper()
		at = at.Add(time.Minute)
		r, err := f(replay(t, recs), id(t, at))
		if err != nil {
			t.Fatal(err)
		}
		recs = append(recs, r)
	}
	switch s {
	case StateDraft:
		add(func(p *PR, rid string) (Record, error) { return p.Act(rid, at, alice, ActionDraft) })
	case StateApproved:
		add(func(p *PR, rid string) (Record, error) { return p.SubmitReview(rid, at, bob, Approve, "") })
	case StateChangesRequested:
		add(func(p *PR, rid string) (Record, error) { return p.SubmitReview(rid, at, bob, RequestChanges, "no") })
	case StateClosed:
		add(func(p *PR, rid string) (Record, error) { return p.Act(rid, at, alice, ActionClose) })
	case StateMerged:
		return nil // not reachable before landing (M5)
	}
	if got := replay(t, recs).State; got != s {
		t.Fatalf("set up %s, got %s", s, got)
	}
	return recs
}

// TestTransitions tries every action in every reachable state: allowed ones
// succeed with the expected result, all others are rejected (E-PR-01).
func TestTransitions(t *testing.T) {
	eval.Rule(t, "E-PR-01")
	after := map[Action]State{ActionClose: StateClosed, ActionDraft: StateDraft}
	states := []State{StateDraft, StateOpen, StateApproved, StateChangesRequested, StateClosed}
	actions := []Action{ActionClose, ActionReopen, ActionReady, ActionDraft}
	for _, s := range states {
		for _, a := range actions {
			recs := prIn(t, s)
			p := replay(t, recs)
			r, err := p.Act(id(t, t0.Add(time.Hour)), t0.Add(time.Hour), carol, a)
			allowed := false
			for _, x := range Transitions[s] {
				allowed = allowed || x == a
			}
			if !allowed {
				if !errors.Is(err, ErrRule) {
					t.Errorf("%s in %s: got %v, want rejected", a, s, err)
				}
				continue
			}
			if err != nil {
				t.Errorf("%s in %s: %v", a, s, err)
				continue
			}
			got := replay(t, append(recs, r)).State
			want, fixed := after[a]
			if !fixed {
				// ready and reopen return to the state the reviews give.
				want = map[State]State{StateDraft: StateOpen, StateClosed: StateOpen}[s]
			}
			if got != want {
				t.Errorf("%s in %s: now %s, want %s", a, s, got, want)
			}
		}
	}
	// Reviews and revisions are refused on a closed PR.
	p := replay(t, prIn(t, StateClosed))
	if _, err := p.SubmitReview(id(t, t0), t0, bob, Approve, ""); !errors.Is(err, ErrRule) {
		t.Errorf("review of closed PR: %v", err)
	}
	if _, err := p.Revise(id(t, t0), t0, alice, "b1", "h9"); !errors.Is(err, ErrRule) {
		t.Errorf("revise closed PR: %v", err)
	}
	if len(Transitions[StateMerged]) != 0 {
		t.Error("a merged PR must allow no action")
	}
}

func TestAmendReview(t *testing.T) {
	eval.Rule(t, "E-CORE-04")
	recs := openPR(t)
	r, _ := replay(t, recs).SubmitReview(id(t, t0.Add(time.Minute)), t0.Add(time.Minute), bob, RequestChanges, "Fix it.")
	recs = append(recs, r)
	review := r.ID
	p := replay(t, recs)
	if _, err := p.AmendReview(id(t, t0), t0, carol, review, "x", false); !errors.Is(err, ErrRule) {
		t.Errorf("someone else amends: %v", err)
	}
	if _, err := p.AmendReview(id(t, t0), t0, bob, review, "", false); !errors.Is(err, ErrRule) {
		t.Errorf("empty body on request-changes: %v", err)
	}
	r, err := p.AmendReview(id(t, t0.Add(2*time.Minute)), t0.Add(2*time.Minute), bob, review, "Fix it, please.", false)
	if err != nil {
		t.Fatal(err)
	}
	recs = append(recs, r)
	p = replay(t, recs)
	if p.Reviews[0].Body != "Fix it, please." || p.State != StateChangesRequested || len(p.Reviews[0].Amendments) != 1 {
		t.Fatalf("after edit: %+v %s", p.Reviews[0], p.State)
	}
	r, _ = p.AmendReview(id(t, t0.Add(3*time.Minute)), t0.Add(3*time.Minute), bob, review, "", true)
	p = replay(t, append(recs, r))
	if !p.Reviews[0].Retracted || p.State != StateOpen {
		t.Fatalf("a retracted verdict must not count: %+v %s", p.Reviews[0], p.State)
	}
	// The original record is still there, unchanged (R-REV-04).
	if p.Records[1].Review.Body != "Fix it." {
		t.Fatal("the original review record changed")
	}
}

func TestParseDiffAndMapLines(t *testing.T) {
	eval.Rule(t, "E-REV-01")
	patch := "diff --git a/a.go b/a.go\nindex 1..2 100644\n--- a/a.go\n+++ b/a.go\n" +
		"@@ -3,0 +4,2 @@ func x\n+one\n+two\n" + // insert 2 lines after line 3
		"@@ -10,2 +12,1 @@\n-x\n-y\n+z\n" + // lines 10-11 became line 12
		"diff --git a/gone.go b/gone.go\ndeleted file mode 100644\n--- a/gone.go\n+++ /dev/null\n@@ -1,2 +0,0 @@\n-a\n-b\n"
	files, err := ParseDiff(patch)
	if err != nil || len(files) != 2 {
		t.Fatalf("%+v %v", files, err)
	}
	// How the old lines of a.go map to its new lines:
	//
	//   old lines   new lines   what happened
	//   ---------   ---------   ----------------------------------------
	//     1 - 3       1 - 3     unchanged
	//       -         4 - 5     "one", "two" inserted after old line 3
	//     4 - 9       6 - 11    unchanged, moved down 2
	//    10 - 11        12      "x", "y" replaced by "z"
	//    12 - ...    13 - ...   unchanged, moved down 1 (+2 -1)
	//
	// A comment follows its lines to their new place, or becomes outdated
	// when any of its lines changed or something was inserted inside it.
	f := files[0]
	cases := []struct {
		start, end, ns, ne int
		ok                 bool
	}{
		{1, 3, 1, 3, true},     // above the insertion
		{5, 6, 7, 8, true},     // shifted by the insertion
		{3, 4, 0, 0, false},    // insertion inside the range
		{10, 10, 0, 0, false},  // changed
		{13, 14, 14, 15, true}, // below both: +2 -1
	}
	for _, c := range cases {
		ns, ne, ok := f.MapLines(c.start, c.end)
		if ok != c.ok || (ok && (ns != c.ns || ne != c.ne)) {
			t.Errorf("lines %d-%d: got %d-%d %v, want %d-%d %v", c.start, c.end, ns, ne, ok, c.ns, c.ne, c.ok)
		}
	}
	if _, _, ok := files[1].MapLines(1, 1); ok {
		t.Error("a deleted file must make comments outdated")
	}
	// Only new lines inside a hunk can be commented on: 4-5 and 12 here
	// (git diff -U0 above, so hunks hold no unchanged context lines).
	if !f.Commentable(4, 5) || !f.Commentable(12, 12) || f.Commentable(6, 11) {
		t.Error("commentable lines are those inside a hunk")
	}
}

// TestParseDiffQuotedPaths: git quotes paths with special characters
// ("sp \303\251.txt") and ends header paths with a tab when they contain a
// space; the parser must return the real path.
func TestParseDiffQuotedPaths(t *testing.T) {
	eval.Rule(t, "E-REV-01")
	patch := "diff --git \"a/sp \\303\\251\\\"x.txt\" \"b/sp \\303\\251\\\"x.txt\"\n" +
		"--- \"a/sp \\303\\251\\\"x.txt\"\t\n+++ \"b/sp \\303\\251\\\"x.txt\"\t\n@@ -1 +1 @@\n-a\n+b\n" +
		"diff --git a/plain name.txt b/plain name.txt\n--- a/plain name.txt\t\n+++ b/plain name.txt\t\n@@ -1 +1 @@\n-a\n+b\n"
	files, err := ParseDiff(patch)
	if err != nil || len(files) != 2 {
		t.Fatalf("%+v %v", files, err)
	}
	if files[0].NewPath != "sp é\"x.txt" || files[0].OldPath != "sp é\"x.txt" {
		t.Errorf("quoted path parsed as %q", files[0].NewPath)
	}
	if files[1].NewPath != "plain name.txt" {
		t.Errorf("path with a space parsed as %q", files[1].NewPath)
	}
}

// TestParseDiffHeaderLookalikes: changed lines that look like file headers
// are content. git shows the removed SQL comment "-- old" as "--- old" and
// the added line "++ new" as "+++ new".
//
//	old a.sql     new a.sql
//	1 -- old      1 ++ new
//	2 (blank)     2 more
//	3 select 1    3 (blank)
//	              4 select 1    a comment on old line 3 moves to line 4
func TestParseDiffHeaderLookalikes(t *testing.T) {
	eval.Rule(t, "E-REV-01")
	files, err := ParseDiff("diff --git a/a.sql b/a.sql\nindex 1..2 100644\n--- a/a.sql\n+++ b/a.sql\n" +
		"@@ -1,2 +1,3 @@\n--- old\n+++ new\n+more\n\n" + // blank line 2, as diff.suppressBlankEmpty prints it
		"diff --git a/b.txt b/b.txt\n--- a/b.txt\n+++ b/b.txt\n@@ -1 +1 @@\n-a\n+b\n")
	if err != nil || len(files) != 2 {
		t.Fatalf("%+v %v", files, err)
	}
	if f := files[0]; f.OldPath != "a.sql" || f.NewPath != "a.sql" {
		t.Errorf("paths %q and %q, want a.sql for both", f.OldPath, f.NewPath)
	}
	if start, end, ok := files[0].MapLines(3, 3); start != 4 || end != 4 || !ok {
		t.Errorf("old line 3 is at %d-%d %v, want 4", start, end, ok)
	}
	if f := files[1]; f.OldPath != "b.txt" || f.NewPath != "b.txt" {
		t.Errorf("the next file's paths are %q and %q, want b.txt", f.OldPath, f.NewPath)
	}
}

// TestParseDiffLines: each hunk keeps its lines, numbered as in the file
// they are in.
//
//	old             new             lines: old new
//	7 keep          7 keep          unchanged  7   7  keep
//	8 -- old        8 new           removed    8   -  -- old
//	                9 (blank)       added      -   8  new
//	                                added      -   9  (blank), no newline at the end
func TestParseDiffLines(t *testing.T) {
	eval.Rule(t, "E-PR-03")
	files, err := ParseDiff("diff --git a/a.sql b/a.sql\n--- a/a.sql\n+++ b/a.sql\n" +
		"@@ -7,2 +7,3 @@ select\n keep\n--- old\n+new\n+\n\\ No newline at end of file\n")
	if err != nil || len(files) != 1 || len(files[0].Hunks) != 1 {
		t.Fatalf("%+v %v", files, err)
	}
	want := []DiffLine{
		{Kind: LineUnchanged, Old: 7, New: 7, Text: "keep"},
		{Kind: LineRemoved, Old: 8, Text: "-- old"},
		{Kind: LineAdded, New: 8, Text: "new"},
		{Kind: LineAdded, New: 9, Text: "", NoNewline: true},
	}
	if got := files[0].Hunks[0].Lines; !slices.Equal(got, want) {
		t.Errorf("lines\n%+v, want\n%+v", got, want)
	}
}
