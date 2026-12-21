package core

import (
	"errors"
	"testing"
	"time"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestCheckRecords: a check result is recorded with actor, revision, status
// and log pointer, and is accepted only for the current revision's head
// (R-CHK-01). The latest result per check name counts.
func TestCheckRecords(t *testing.T) {
	eval.Rule(t, "E-CHK-01")
	ci := Actor{Name: "ci", Email: "ci@agents.mint.invalid", Kind: Agent}
	recs := openPR(t)
	add := func(at time.Time, name string, s CheckStatus, head string) error {
		r, err := replay(t, recs).RecordCheck(id(t, at), at, ci, Check{Name: name, Status: s, Head: head, Log: "https://ci.example/1"})
		if err == nil {
			recs = append(recs, r)
		}
		return err
	}
	at := t0.Add(time.Minute)
	if err := add(at, "test", CheckFail, "h1"); err != nil {
		t.Fatal(err)
	}
	if err := add(at.Add(time.Minute), "test", CheckPass, "h1"); err != nil {
		t.Fatal(err)
	}
	if err := add(at.Add(2*time.Minute), "lint", CheckPass, "h1"); err != nil {
		t.Fatal(err)
	}
	p := replay(t, recs)
	got := p.CurrentChecks()
	if len(got) != 2 || got["test"].Status != CheckPass || got["lint"].Revision != 1 || got["test"].Actor != ci {
		t.Fatalf("current checks: %+v", got)
	}

	for name, err := range map[string]error{
		"other head":     add(at.Add(3*time.Minute), "test", CheckPass, "h0"),
		"unknown status": add(at.Add(3*time.Minute), "test", "maybe", "h1"),
		"no name":        add(at.Add(3*time.Minute), " ", CheckPass, "h1"),
	} {
		if !errors.Is(err, ErrRule) {
			t.Errorf("%s: %v, want a rule violation", name, err)
		}
	}

	// A new revision starts with no checks.
	r, _ := p.Revise(id(t, at.Add(4*time.Minute)), at.Add(4*time.Minute), alice, "b1", "h2")
	if n := len(replay(t, append(recs, r)).CurrentChecks()); n != 0 {
		t.Errorf("checks after a new revision: %d, want 0", n)
	}
}
