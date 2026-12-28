package api

import (
	"strings"
	"testing"
)

// TestReviewerAnswer turns the reviewer agent's answer into a review
// (R-REV-08). The first row that applies decides:
//
//	the PR touches a critical area   →   escalate, critical-area
//	a critical finding               →   escalate, critical-finding
//	confidence below the threshold   →   escalate, low-confidence
//	a question for a human           →   escalate, judgement
//	a blocking finding               →   request-changes
//	none of these                    →   approve
//
// A critical-area escalation leaves its rule empty: the service fills in
// the areas and asks their owners.
func TestReviewerAnswer(t *testing.T) {
	const minor = `{"path":"a.go","start_line":3,"end_line":4,"severity":"minor","text":"Typo in the error."}`
	blocking := strings.Replace(minor, "minor", "blocking", 1)
	critical := strings.Replace(minor, "minor", "critical", 1)
	auth := []CriticalArea{{Name: "auth"}}
	for name, c := range map[string]struct {
		areas                          []CriticalArea
		confidence, findings, question string
		verdict, trigger, rule, asks   string
	}{
		"nothing found":       {nil, "0.9", "", "", "approve", "", "", ""},
		"minor finding":       {nil, "0.9", minor, "", "approve", "", "", ""},
		"at the threshold":    {nil, "0.7", "", "", "approve", "", "", ""},
		"blocking finding":    {nil, "0.9", minor + "," + blocking, "", "request-changes", "", "", ""},
		"question":            {nil, "0.9", blocking, "Tabs or pages?", "escalate", "judgement", "", "Tabs or pages?"},
		"unsure":              {nil, "0.6", "", "", "escalate", "low-confidence", "confidence 0.6 is below 0.7", "Is this change right?"},
		"unsure, question":    {nil, "0.6", "", "Tabs or pages?", "escalate", "low-confidence", "confidence 0.6 is below 0.7", "Tabs or pages?"},
		"critical finding":    {nil, "0.6", minor + "," + critical, "", "escalate", "critical-finding", "a.go:3", "a.go:3"},
		"area, nothing found": {auth, "0.9", "", "", "escalate", "critical-area", "", "Can this change to auth land?"},
		"area and critical":   {auth, "0.9", critical, "", "escalate", "critical-area", "", "Can this change to auth land?"},
	} {
		t.Run(name, func(t *testing.T) {
			answer := `{"summary":"Adds a login.","confidence":` + c.confidence + `,"findings":[` + c.findings + `],"question":"` + c.question + `"}`
			in, err := reviewFrom([]byte(answer), c.areas, 0.7)
			if err != nil {
				t.Fatal(err)
			}
			if in.Verdict != c.verdict {
				t.Fatalf("verdict %s, want %s", in.Verdict, c.verdict)
			}
			found := strings.Count(c.findings, "{")
			if c.trigger == "" {
				if in.Escalation != nil || in.Body != "Adds a login." || len(in.Comments) != found {
					t.Errorf("%+v, want the summary and %d comments", in, found)
				}
				return
			}
			e := in.Escalation
			if e == nil || e.Trigger != c.trigger || e.Rule != c.rule || !strings.Contains(e.Question, c.asks) {
				t.Fatalf("escalation %+v, want %s, rule %q, asking %q", e, c.trigger, c.rule, c.asks)
			}
			// An escalation has no line comments: the findings are in its text.
			if in.Body != "" || len(in.Comments) != 0 || !strings.HasPrefix(e.Assessment, "Adds a login.") || strings.Count(e.Assessment, "a.go:3-4") != found {
				t.Errorf("%+v, want the summary and %d findings in the assessment", in, found)
			}
		})
	}
}

// TestReviewerAnswerRefused: an answer that does not follow the schema is
// not turned into a review.
func TestReviewerAnswerRefused(t *testing.T) {
	for name, answer := range map[string]string{
		"not JSON":         `I approve.`,
		"no findings list": `{"summary":"Fine.","confidence":0.9,"question":""}`,
		"own verdict":      `{"summary":"Fine.","confidence":0.9,"findings":[],"question":"","verdict":"approve"}`,
		"confidence of 90": `{"summary":"Fine.","confidence":90,"findings":[],"question":""}`,
	} {
		if in, err := reviewFrom([]byte(answer), nil, 0.7); err == nil || !strings.Contains(err.Error(), "reviewer") {
			t.Errorf("%s: %+v, %v, want an error about the reviewer's answer", name, in, err)
		}
	}
}
