package core

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestLandingRecord: a PR may land only when approved, with no open
// escalations and every required check passed on the current revision
// (R-MRG-01). The landing record keeps the approvers, checks, strategy
// and resulting commits, and the PR is merged (R-MRG-10).
//
//	step                      ReadyToLand
//	opened                    no: not approved
//	+ Bob approves            no: check "test" has not passed
//	+ check test fails        no: check "test" has not passed
//	+ check test passes       yes ──► Land ──► merged; Land again: refused
func TestLandingRecord(t *testing.T) {
	eval.Rule(t, "E-MRG-01", "E-MRG-09")
	pol := Policy{RequiredApprovals: 1, RequiredChecks: []string{"test"}}
	ci := Actor{Name: "ci", Email: "ci@agents.mint.invalid", Kind: Agent}
	mint := Actor{Name: "mint", Email: "mint@agents.mint.invalid", Kind: Agent}
	recs := openPR(t)
	at := t0
	load := func() *PR {
		t.Helper()
		p, err := Replay(recs, pol)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	add := func(r Record, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		recs = append(recs, r)
	}
	next := func() (string, time.Time) { at = at.Add(time.Minute); return id(t, at), at }
	notReady := func(want string) {
		t.Helper()
		if err := load().ReadyToLand(); !errors.Is(err, ErrRule) || !strings.Contains(err.Error(), want) {
			t.Fatalf("ReadyToLand: %v, want a refusal mentioning %q", err, want)
		}
	}

	notReady("not approved")
	rid, now := next()
	add(load().SubmitReview(rid, now, bob, Approve, ""))
	notReady(`check "test" has not passed`)
	rid, now = next()
	add(load().RecordCheck(rid, now, ci, Check{Name: "test", Status: CheckFail, Head: "h1"}))
	notReady(`check "test" has not passed`)
	rid, now = next()
	add(load().RecordCheck(rid, now, ci, Check{Name: "test", Status: CheckPass, Head: "h1"}))
	if err := load().ReadyToLand(); err != nil {
		t.Fatalf("ReadyToLand: %v", err)
	}

	sha := func(c string) string { return strings.Repeat(c, 40) }
	rid, now = next()
	add(load().Land(rid, now, mint, Landing{Strategy: StrategyRebase, From: sha("0"), To: sha("2"), Commits: []string{sha("1"), sha("2")}}))
	data, err := json.Marshal(recs[len(recs)-1])
	if err != nil {
		t.Fatal(err)
	}
	eval.ValidateJSON(t, "record", data)
	p := load()
	l := p.Landed
	if p.State != StateMerged || l == nil || l.Revision != 1 || l.Target != "main" || l.To != sha("2") ||
		len(l.Approvers) != 1 || l.Approvers[0] != "Bob <bob@example.com>" || len(l.Checks) != 1 || l.Checks[0] != "test" {
		t.Fatalf("state %s, landing %+v", p.State, l)
	}
	rid, now = next()
	if _, err := p.Land(rid, now, mint, Landing{Strategy: StrategyRebase, From: sha("2"), To: sha("3"), Commits: []string{sha("3")}}); !errors.Is(err, ErrRule) {
		t.Errorf("landing a merged PR: %v, want a refusal", err)
	}
}
