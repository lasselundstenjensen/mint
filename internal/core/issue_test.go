package core

import (
	"errors"
	"testing"
	"time"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

func newIssue(t *testing.T) []Record {
	t.Helper()
	r, err := OpenIssue(id(t, t0), t0, alice, "feat: greet", "Say hello.")
	if err != nil {
		t.Fatal(err)
	}
	return []Record{r}
}

func replayIssue(t *testing.T, recs []Record) *Issue {
	t.Helper()
	is, err := ReplayIssue(recs)
	if err != nil {
		t.Fatal(err)
	}
	return is
}

func allow(l string) bool { return l == "factory" || l == "bug" }

func TestIssueLifecycle(t *testing.T) {
	eval.Rule(t, "E-ISS-02")
	recs := newIssue(t)
	at := t0
	step := func(f func(is *Issue, rid string) (Record, error)) *Issue {
		t.Helper()
		at = at.Add(time.Minute)
		r, err := f(replayIssue(t, recs), id(t, at))
		if err != nil {
			t.Fatal(err)
		}
		recs = append(recs, r)
		return replayIssue(t, recs)
	}
	is := replayIssue(t, recs)
	if is.State != IssueOpen || len(is.Labels) != 0 {
		t.Fatalf("new issue: %+v", is)
	}
	step(func(is *Issue, rid string) (Record, error) { return is.SetLabel(rid, at, bob, "factory", true, allow) })
	step(func(is *Issue, rid string) (Record, error) { return is.SetLabel(rid, at, bob, "bug", true, allow) })
	step(func(is *Issue, rid string) (Record, error) { return is.SetLabel(rid, at, bob, "bug", false, allow) })
	step(func(is *Issue, rid string) (Record, error) {
		return is.SetAssignee(rid, at, bob, "carol@example.com", true)
	})
	step(func(is *Issue, rid string) (Record, error) {
		return is.Edit(rid, at, alice, "feat: greet the world", "Hello, world.")
	})
	step(func(is *Issue, rid string) (Record, error) { return is.AddComment(rid, at, carol, "On it.") })
	step(func(is *Issue, rid string) (Record, error) { return is.LinkPR(rid, at, carol, id(t, t0)) })
	step(func(is *Issue, rid string) (Record, error) { return is.SetState(rid, at, carol, IssueClosed) })
	is = step(func(is *Issue, rid string) (Record, error) { return is.SetState(rid, at, alice, IssueOpen) })

	if is.Title != "feat: greet the world" || is.Body != "Hello, world." || is.State != IssueOpen {
		t.Fatalf("issue: %+v", is)
	}
	if len(is.Labels) != 1 || is.Labels[0] != "factory" || len(is.Assignees) != 1 || len(is.Comments) != 1 || len(is.Links) != 1 {
		t.Fatalf("issue: %+v", is)
	}
	// Every change is its own record, in order: the timeline (R-ISS-04).
	if len(is.Records) != 10 || is.Records[0].Type != RecordIssueOpened || is.Records[9].Type != RecordIssueReopened {
		t.Fatalf("timeline: %d records", len(is.Records))
	}
	// Replay ignores input order.
	rev := append([]Record(nil), recs...)
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	if b := replayIssue(t, rev); b.Title != is.Title || b.State != is.State || len(b.Labels) != 1 {
		t.Fatal("replay depends on input order")
	}
}

func TestIssueRules(t *testing.T) {
	eval.Rule(t, "E-ISS-03")
	is := replayIssue(t, newIssue(t))
	cases := map[string]func() (Record, error){
		"no title":       func() (Record, error) { return OpenIssue(id(t, t0), t0, alice, "  ", "") },
		"two-line title": func() (Record, error) { return OpenIssue(id(t, t0), t0, alice, "a\nb", "") },
		"unknown label":  func() (Record, error) { return is.SetLabel(id(t, t0), t0, bob, "urgent", true, allow) },
		"remove absent":  func() (Record, error) { return is.SetLabel(id(t, t0), t0, bob, "bug", false, allow) },
		"same state":     func() (Record, error) { return is.SetState(id(t, t0), t0, bob, IssueOpen) },
		"bad state":      func() (Record, error) { return is.SetState(id(t, t0), t0, bob, "done") },
		"empty comment":  func() (Record, error) { return is.AddComment(id(t, t0), t0, bob, " ") },
		"no-op edit":     func() (Record, error) { return is.Edit(id(t, t0), t0, bob, is.Title, is.Body) },
		"bad link":       func() (Record, error) { return is.LinkPR(id(t, t0), t0, bob, "12") },
		"bad assignee":   func() (Record, error) { return is.SetAssignee(id(t, t0), t0, bob, "", true) },
	}
	for name, f := range cases {
		if _, err := f(); !errors.Is(err, ErrRule) {
			t.Errorf("%s: got %v, want rule error", name, err)
		}
	}
}

func TestSingleRepository(t *testing.T) {
	eval.Rule(t, "E-CORE-06")
	for _, text := range []string{
		"Fixes acme/other#12",
		"see https://github.com/acme/other/issues/3",
		"see https://gitlab.com/acme/other/-/merge_requests/9",
		"https://github.com/acme/other/pull/1",
	} {
		if _, err := OpenIssue(id(t, t0), t0, alice, "t", text); !errors.Is(err, ErrRule) {
			t.Errorf("issue body %q: got %v", text, err)
		}
		if _, err := Open(id(t, t0), t0, alice, Opened{Title: "t", Description: text, SourceBranch: "a", TargetBranch: "main"},
			Revision{Base: "b", Head: "h"}); !errors.Is(err, ErrRule) {
			t.Errorf("PR description %q: got %v", text, err)
		}
	}
	for _, text := range []string{"See issue 01JF0000 and src/main.go#L12", "a/b", "v1.2/3"} {
		if err := CheckSameRepo(text); err != nil {
			t.Errorf("%q flagged: %v", text, err)
		}
	}
}
