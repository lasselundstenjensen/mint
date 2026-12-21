package core

import (
	"slices"
	"strings"
	"time"
)

// Trigger says why a reviewer escalated to a human (R-REV-08).
type Trigger string

const (
	TriggerCriticalArea    Trigger = "critical-area"    // (a) a configured critical area is touched
	TriggerCriticalFinding Trigger = "critical-finding" // (b) a finding of critical severity
	TriggerLowConfidence   Trigger = "low-confidence"   // (c) confidence below the policy's threshold
	TriggerJudgement       Trigger = "judgement"        // (d) needs judgement, expertise or taste
)

// Escalation is what an escalate review asks of a human (R-REV-09).
type Escalation struct {
	Trigger    Trigger  `json:"trigger"`
	Rule       string   `json:"rule,omitempty"` // the area, finding or threshold that fired
	Question   string   `json:"question"`       // what the human must decide
	Assessment string   `json:"assessment"`     // the reviewer's view so far
	Owners     []string `json:"owners"`         // emails of the humans asked; empty: any human
}

func (e Escalation) check() error {
	switch e.Trigger {
	case TriggerCriticalArea, TriggerCriticalFinding, TriggerLowConfidence:
		if strings.TrimSpace(e.Rule) == "" {
			return ruleErr("a %s escalation must name the rule or path that fired", e.Trigger)
		}
	case TriggerJudgement:
	default:
		return ruleErr("unknown escalation trigger %q: use critical-area, critical-finding, low-confidence or judgement", e.Trigger)
	}
	switch {
	case strings.TrimSpace(e.Question) == "":
		return ruleErr("an escalation needs a question for the human")
	case strings.TrimSpace(e.Assessment) == "":
		return ruleErr("an escalation needs the reviewer's assessment so far")
	}
	for _, text := range []string{e.Rule, e.Question, e.Assessment} {
		if err := CheckSameRepo(text); err != nil {
			return err
		}
	}
	return nil
}

// asks reports whether a can resolve the escalation: a human among its
// owners, or any human when it names none (or, for records written before
// escalations had details, has no details at all).
func (e *Escalation) asks(a Actor) bool {
	if a.Kind != Human {
		return false
	}
	return e == nil || len(e.Owners) == 0 || slices.Contains(e.Owners, a.Email)
}

// Escalate validates an escalate review of the current revision. The
// review's body is the escalation's question.
func (p *PR) Escalate(id string, at time.Time, reviewer Actor, e Escalation) (Record, error) {
	if p.Terminal() {
		return Record{}, ruleErr("PR %s is %s", p.ID, p.State)
	}
	if err := e.check(); err != nil {
		return Record{}, err
	}
	if e.Owners == nil {
		e.Owners = []string{}
	}
	cur := p.Current()
	rev := Review{Revision: cur.Number, Head: cur.Head, Verdict: Escalate, Body: e.Question, Escalation: &e}
	return Record{Schema: Schema, ID: id, PR: p.ID, Type: RecordReviewed, At: at, Actor: reviewer, Review: &rev}, nil
}
