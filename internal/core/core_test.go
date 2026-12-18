package core

import (
	"errors"
	"testing"
	"time"
)

var (
	t0     = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	alice  = Actor{Name: "Alice", Email: "alice@example.com", Kind: Human}
	bob    = Actor{Name: "Bob", Email: "bob@example.com", Kind: Human}
	carol  = Actor{Name: "Carol", Email: "carol@example.com", Kind: Human}
	opened = Opened{Title: "feat: x", SourceBranch: "feat/x", TargetBranch: "main"}
)

func id(t *testing.T, at time.Time) string {
	t.Helper()
	s, err := NewID(at)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func openPR(t *testing.T) []Record {
	t.Helper()
	r, err := Open(id(t, t0), t0, alice, opened, Revision{Base: "b1", Head: "h1"})
	if err != nil {
		t.Fatal(err)
	}
	return []Record{r}
}

func replay(t *testing.T, recs []Record) *PR {
	t.Helper()
	p, err := Replay(recs, Policy{RequiredApprovals: 1})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNewIDSortsAndIsValid(t *testing.T) {
	a, b := id(t, t0), id(t, t0.Add(time.Millisecond))
	if !ValidID(a) || !ValidID(b) {
		t.Fatalf("invalid ids %s %s", a, b)
	}
	if a >= b {
		t.Fatalf("ids do not sort by time: %s >= %s", a, b)
	}
	seen := map[string]bool{}
	for i := 0; i < 10000; i++ {
		s := id(t, t0)
		if seen[s] {
			t.Fatalf("collision %s", s)
		}
		seen[s] = true
	}
}

func TestOpenValidates(t *testing.T) {
	cases := map[string]Opened{
		"no title":    {SourceBranch: "a", TargetBranch: "main"},
		"same branch": {Title: "t", SourceBranch: "main", TargetBranch: "main"},
	}
	for name, o := range cases {
		if _, err := Open(id(t, t0), t0, alice, o, Revision{Base: "b", Head: "h"}); !errors.Is(err, ErrRule) {
			t.Errorf("%s: got %v, want rule error", name, err)
		}
	}
	if _, err := Open(id(t, t0), t0, alice, opened, Revision{Base: "b", Head: "b"}); !errors.Is(err, ErrRule) {
		t.Errorf("empty PR: got %v, want rule error", err)
	}
}

func TestReviewLoop(t *testing.T) {
	recs := openPR(t)
	p := replay(t, recs)
	if p.State != StateOpen || p.Current().Number != 1 {
		t.Fatalf("new PR: state %s rev %d", p.State, p.Current().Number)
	}

	r, err := p.SubmitReview(id(t, t0.Add(1*time.Minute)), t0.Add(time.Minute), bob, RequestChanges, "fix it")
	if err != nil {
		t.Fatal(err)
	}
	recs = append(recs, r)
	p = replay(t, recs)
	if p.State != StateChangesRequested {
		t.Fatalf("after request-changes: %s", p.State)
	}

	r, err = p.Revise(id(t, t0.Add(2*time.Minute)), t0.Add(2*time.Minute), alice, "b1", "h2")
	if err != nil {
		t.Fatal(err)
	}
	recs = append(recs, r)
	p = replay(t, recs)
	if p.State != StateOpen || p.Current().Number != 2 {
		t.Fatalf("after revise: state %s rev %d (old verdicts must not count)", p.State, p.Current().Number)
	}

	r, err = p.SubmitReview(id(t, t0.Add(3*time.Minute)), t0.Add(3*time.Minute), bob, Approve, "")
	if err != nil {
		t.Fatal(err)
	}
	recs = append(recs, r)
	p = replay(t, recs)
	if p.State != StateApproved {
		t.Fatalf("after approve: %s", p.State)
	}
	if p.Reviews[1].Head != "h2" || p.Reviews[1].Revision != 2 {
		t.Fatalf("approval must name the reviewed revision: %+v", p.Reviews[1])
	}

	// Another reviewer requesting changes blocks the approval.
	r, _ = p.SubmitReview(id(t, t0.Add(4*time.Minute)), t0.Add(4*time.Minute), carol, RequestChanges, "no")
	p = replay(t, append(recs, r))
	if p.State != StateChangesRequested {
		t.Fatalf("mixed verdicts: %s", p.State)
	}
}

func TestApprovalDoesNotCarryToNewRevision(t *testing.T) { // R-REV-03
	recs := openPR(t)
	p := replay(t, recs)
	r, _ := p.SubmitReview(id(t, t0.Add(time.Minute)), t0.Add(time.Minute), bob, Approve, "")
	recs = append(recs, r)
	p = replay(t, recs)
	r, _ = p.Revise(id(t, t0.Add(2*time.Minute)), t0.Add(2*time.Minute), alice, "b1", "h2")
	p = replay(t, append(recs, r))
	if p.State != StateOpen {
		t.Fatalf("approval of revision 1 counted for revision 2: %s", p.State)
	}
}

func TestReviewRules(t *testing.T) {
	p := replay(t, openPR(t))
	if _, err := p.SubmitReview(id(t, t0), t0, alice, Approve, ""); !errors.Is(err, ErrRule) {
		t.Errorf("self-approval: got %v", err)
	}
	if _, err := p.SubmitReview(id(t, t0), t0, bob, "lgtm", ""); !errors.Is(err, ErrRule) {
		t.Errorf("unknown verdict: got %v", err)
	}
	if _, err := p.SubmitReview(id(t, t0), t0, bob, RequestChanges, ""); !errors.Is(err, ErrRule) {
		t.Errorf("request-changes without body: got %v", err)
	}
	if _, err := p.Revise(id(t, t0), t0, alice, "b1", "h1"); !errors.Is(err, ErrRule) {
		t.Errorf("revise without new head: got %v", err)
	}
}

func TestReplayIsOrderIndependent(t *testing.T) {
	recs := openPR(t)
	p := replay(t, recs)
	r1, _ := p.SubmitReview(id(t, t0.Add(time.Minute)), t0.Add(time.Minute), bob, Comment, "hm")
	r2, _ := p.SubmitReview(id(t, t0.Add(2*time.Minute)), t0.Add(2*time.Minute), carol, Approve, "")
	a := replay(t, []Record{recs[0], r1, r2})
	b := replay(t, []Record{r2, r1, recs[0]})
	if a.State != b.State || len(a.Reviews) != len(b.Reviews) || a.Reviews[0].ID != b.Reviews[0].ID {
		t.Fatal("replay depends on input order")
	}
}
