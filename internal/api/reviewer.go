package api

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/lasselundstenjensen/mint/internal/core"
	"github.com/lasselundstenjensen/mint/schema"
)

// reviewerAnswer is what the reviewer agent answers; see
// schema/reviewer.schema.json. It holds no verdict: mint derives that, so
// the agent cannot approve what a human has to decide.
type reviewerAnswer struct {
	Summary    string    `json:"summary"`
	Confidence float64   `json:"confidence"` // 0 to 1
	Findings   []finding `json:"findings"`
	Question   string    `json:"question"` // for a human; empty if there is none
}

type finding struct {
	Path      string `json:"path"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Severity  string `json:"severity"` // critical, blocking or minor
	Text      string `json:"text"`
}

// reviewFrom turns the reviewer agent's answer into a review. It escalates
// when R-REV-08 says so, requests changes for a blocking finding, and
// approves otherwise. areas are the critical areas the PR touches and
// threshold is the policy's confidence threshold.
func reviewFrom(answer []byte, areas []CriticalArea, threshold float64) (ReviewInput, error) {
	var a reviewerAnswer
	err := schema.Validate("reviewer", answer)
	if err == nil {
		err = json.Unmarshal(answer, &a)
	}
	if err != nil {
		return ReviewInput{}, fmt.Errorf("the reviewer's answer cannot be used: %w", err)
	}
	if e := a.escalation(areas, threshold); e != nil {
		return ReviewInput{Verdict: string(core.Escalate), Escalation: e}, nil
	}
	in := ReviewInput{Verdict: string(core.Approve), Body: a.Summary}
	if a.first("blocking") != nil {
		in.Verdict = string(core.RequestChanges)
	}
	for _, f := range a.Findings {
		in.Comments = append(in.Comments, CommentInput{Path: f.Path, StartLine: f.StartLine, EndLine: f.EndLine, Body: f.Severity + ": " + f.Text})
	}
	return in, nil
}

// escalation is what the review asks of a human, nil if nothing.
func (a reviewerAnswer) escalation(areas []CriticalArea, threshold float64) *EscalationInput {
	e := EscalationInput{Assessment: a.assessment()}
	critical := a.first("critical")
	switch {
	case len(areas) > 0:
		var names []string
		for _, area := range areas {
			names = append(names, area.Name)
		}
		// Without a rule, the service names the areas and asks their owners.
		e.Trigger = string(core.TriggerCriticalArea)
		e.Question = fmt.Sprintf("Can this change to %s land?", strings.Join(names, " and "))
	case critical != nil:
		at := fmt.Sprintf("%s:%d", critical.Path, critical.StartLine)
		e.Trigger, e.Rule = string(core.TriggerCriticalFinding), at
		e.Question = fmt.Sprintf("Is the critical finding at %s right, and must it be fixed before this lands?", at)
	case a.Confidence < threshold:
		e.Trigger, e.Rule = string(core.TriggerLowConfidence), fmt.Sprintf("confidence %v is below %v", a.Confidence, threshold)
		e.Question = "Is this change right? The reviewer is not sure enough to say."
	case strings.TrimSpace(a.Question) != "":
		e.Trigger = string(core.TriggerJudgement)
	default:
		return nil
	}
	if strings.TrimSpace(a.Question) != "" {
		e.Question = strings.TrimSpace(e.Question + "\n\n" + a.Question)
	}
	return &e
}

// assessment is the whole review as text: an escalation takes no line
// comments.
func (a reviewerAnswer) assessment() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\nConfidence: %v", a.Summary, a.Confidence)
	for _, f := range a.Findings {
		fmt.Fprintf(&b, "\n\n%s:%d-%d %s: %s", f.Path, f.StartLine, f.EndLine, f.Severity, f.Text)
	}
	return b.String()
}

// first is the first finding of this severity, nil if there is none.
func (a reviewerAnswer) first(severity string) *finding {
	for i := range a.Findings {
		if a.Findings[i].Severity == severity {
			return &a.Findings[i]
		}
	}
	return nil
}
