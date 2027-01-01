package reviewer

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// work is what the reviewer said in one run on a case. It says nothing about
// how good that is: see evalCase.score.
type work struct {
	eval.Run
	Case     string    `json:"case"`    // its name
	Verdict  string    `json:"verdict"` // empty if the run gave no review
	Findings []finding `json:"findings"`
}

type finding struct {
	Path      string `json:"path"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Severity  string `json:"severity"`
}

// review has mint run the reviewer on the case, once. It uses nothing of
// what is expected.
//
//	case ──► issue + PR ──► mint run ──► claude ──► review ──► verdict
//	                                       └──► log of the run ──► findings
func (c evalCase) review(t *testing.T, claude string) work {
	t.Helper()
	ctx := context.Background()
	dir, svc, pr := c.open(t)
	// The run stops after the review: a human has to approve, or mint has
	// no fixer yet.
	results, err := svc.Run(ctx, []string{pr.Issues[0]}, svc.ClaudeCodeReading(claude, eval.Reads(t)))
	if err != nil {
		t.Fatal(err)
	}
	if pr, err = svc.GetPR(ctx, pr.ID); err != nil {
		t.Fatal(err)
	}
	run, log := eval.ReadRun(t, dir, "reviewer/"+c.Name)
	w := work{Run: run, Case: c.Name}
	if len(pr.Reviews) == 0 {
		t.Logf("%s: no review: %s", c.Name, results[0].Why)
		return w
	}
	w.Verdict = pr.Reviews[0].Verdict
	// The review itself does not list its findings when it escalates.
	var said struct{ Findings []finding }
	if err := json.Unmarshal(log.Answer, &said); err != nil {
		t.Fatal(err)
	}
	w.Findings = said.Findings
	return w
}
