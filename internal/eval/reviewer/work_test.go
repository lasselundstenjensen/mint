package reviewer

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// work is what the reviewer said in one run on a case. It says nothing about
// how good that is: see evalCase.score.
type work struct {
	Case     string // its name
	Verdict  string // empty if the run gave no review
	Findings []finding
	Agent    *api.AgentRun // nil if the run gave no review
	CLI      string        // version of Claude Code
}

type finding struct {
	Path      string
	StartLine int `json:"start_line"`
	EndLine   int `json:"end_line"`
	Severity  string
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
	w := work{Case: c.Name}
	if len(pr.Reviews) == 0 {
		t.Logf("%s: no review: %s", c.Name, results[0].Why)
		return w
	}
	w.Verdict, w.Agent = pr.Reviews[0].Verdict, pr.Timeline[len(pr.Timeline)-1].Run
	w.Findings, w.CLI = readLog(t, filepath.Join(dir, ".git", "mint", "runs", w.Agent.ID+".json"))
	return w
}

// readLog takes the findings from the log of a run. The review itself does
// not list them when it escalates.
func readLog(t *testing.T, path string) ([]finding, string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var log struct {
		CLI    string
		Answer struct{ Findings []finding }
	}
	if err := json.Unmarshal(data, &log); err != nil {
		t.Fatal(err)
	}
	return log.Answer.Findings, log.CLI
}
