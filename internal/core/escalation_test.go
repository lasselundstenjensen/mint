package core

import (
	"errors"
	"testing"
	"time"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestEscalationRecord: an escalation records its trigger, the rule or path
// that fired, a question for the human, the reviewer's assessment so far
// and the owners asked (R-REV-09).
func TestEscalationRecord(t *testing.T) {
	eval.Rule(t, "E-REV-04")
	at := t0.Add(time.Minute)
	good := Escalation{
		Trigger:    TriggerCriticalArea,
		Rule:       "auth",
		Question:   "Is storing the token in a cookie acceptable here?",
		Assessment: "The change looks correct; the cookie is HttpOnly but not SameSite.",
		Owners:     []string{"sec@example.com"},
	}
	p := replay(t, openPR(t))
	r, err := p.Escalate(id(t, at), at, robot, good)
	if err != nil {
		t.Fatal(err)
	}
	got := replay(t, append(openPR(t), r)).Reviews[0]
	if got.Verdict != Escalate || got.Escalation == nil || got.Escalation.Rule != "auth" || got.Escalation.Owners[0] != "sec@example.com" {
		t.Fatalf("replayed escalation: %+v", got)
	}

	bad := map[string]func(e *Escalation){
		"unknown trigger": func(e *Escalation) { e.Trigger = "mood" },
		"no question":     func(e *Escalation) { e.Question = " " },
		"no assessment":   func(e *Escalation) { e.Assessment = "" },
		"no rule":         func(e *Escalation) { e.Rule = "" },
	}
	for name, change := range bad {
		e := good
		change(&e)
		if _, err := p.Escalate(id(t, at), at, robot, e); !errors.Is(err, ErrRule) {
			t.Errorf("%s: %v, want a rule violation", name, err)
		}
	}
	// Judgement calls need no rule: the question says what is to decide.
	e := good
	e.Trigger, e.Rule = TriggerJudgement, ""
	if _, err := p.Escalate(id(t, at), at, robot, e); err != nil {
		t.Errorf("judgement without a rule: %v", err)
	}
	if _, err := p.SubmitReview(id(t, at), at, robot, Escalate, "help"); !errors.Is(err, ErrRule) {
		t.Errorf("escalate without the escalation's details: %v, want a rule violation", err)
	}
}
