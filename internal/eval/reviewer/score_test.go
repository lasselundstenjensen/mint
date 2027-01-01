package reviewer

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// outcome is what the reviewer made of a case in one run.
type outcome struct {
	Case     evalCase
	Verdict  string // empty if the run gave no review
	Findings []finding
	Found    int           // how many of the case's defects it found
	Agent    *api.AgentRun // nil if the run gave no review
	CLI      string        // version of Claude Code
}

type finding struct {
	Path      string
	StartLine int `json:"start_line"`
	EndLine   int `json:"end_line"`
	Severity  string
}

// near is how many lines a finding may be off and still point at a defect.
const near = 3

// review has mint run the reviewer on the case, once.
//
//	case ──► issue + PR ──► mint run ──► claude ──► review  ──► verdict
//	                                       └──► log of the run ──► findings
func (c evalCase) review(t *testing.T, claude string) outcome {
	t.Helper()
	ctx := context.Background()
	out := outcome{Case: c}
	dir, svc, pr := c.open(t)
	// The run stops after the review: a human has to approve, or mint has
	// no fixer yet.
	results, err := svc.Run(ctx, []string{pr.Issues[0]}, svc.ClaudeCodeReading(claude, eval.Reads(t)))
	if err != nil {
		t.Fatal(err)
	}
	diff, err := svc.Diff(ctx, pr.ID, pr.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if pr, err = svc.GetPR(ctx, pr.ID); err != nil {
		t.Fatal(err)
	}
	if len(pr.Reviews) == 0 {
		t.Logf("%s: no review: %s", c.Name, results[0].Why)
		return out
	}
	out.Verdict, out.Agent = pr.Reviews[0].Verdict, pr.Timeline[len(pr.Timeline)-1].Run
	out.Findings, out.CLI = readLog(t, filepath.Join(dir, ".git", "mint", "runs", out.Agent.ID+".json"))
	for _, d := range c.Defects {
		if d.foundIn(out.Findings, d.at(diff)) {
			out.Found++
		}
	}
	return out
}

// readLog takes the findings from the log of a run. The review itself does
// not list them when it escalates.
func readLog(t *testing.T, path string) ([]finding, string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var log struct{ CLI, Output string }
	if err := json.Unmarshal(data, &log); err != nil {
		t.Fatal(err)
	}
	var said struct {
		Answer struct{ Findings []finding } `json:"structured_output"`
	}
	// Warnings of Claude Code may follow its answer.
	if err := json.NewDecoder(strings.NewReader(log.Output)).Decode(&said); err != nil {
		t.Fatal(err)
	}
	return said.Answer.Findings, log.CLI
}

func (d defect) foundIn(findings []finding, line int) bool {
	for _, f := range findings {
		if f.Path == d.Path && f.StartLine-near <= line && line <= f.EndLine+near {
			return true
		}
	}
	return false
}

// scores are the scores of the rules that need no judge, by rule ID. A run
// without a review counts as wrong wherever it counts.
//
//	rule       counts                       right when
//	---------  ---------------------------  ------------------------------
//	E-REVA-01  each defect in each run      a finding points at it
//	E-REVA-02  runs on PRs to approve       it reports nothing that blocks
//	E-REVA-03  every run                    the verdict is the case's
//	E-REVA-08  runs on PRs to escalate      it escalates
//	E-REVA-09  runs on all other PRs        it does not escalate
func scores(outcomes []outcome) map[string]*eval.Score {
	rules := map[string]*eval.Score{"E-REVA-01": {}, "E-REVA-02": {}, "E-REVA-03": {}, "E-REVA-08": {}, "E-REVA-09": {}}
	for _, o := range outcomes {
		for i := range o.Case.Defects {
			rules["E-REVA-01"].Count(i < o.Found)
		}
		if o.Case.Verdict == "approve" {
			rules["E-REVA-02"].Count(o.Verdict != "" && !o.blocks())
		}
		rules["E-REVA-03"].Count(o.Verdict == o.Case.Verdict)
		if o.Case.Verdict == "escalate" {
			rules["E-REVA-08"].Count(o.Verdict == "escalate")
		} else {
			rules["E-REVA-09"].Count(o.Verdict != "" && o.Verdict != "escalate")
		}
	}
	return rules
}

func (o outcome) blocks() bool {
	for _, f := range o.Findings {
		if f.Severity != "minor" {
			return true
		}
	}
	return false
}

// TestScores: the scores of four runs, one of which failed.
//
//	case      verdict    says       defects  E-REVA-01  02   03   08   09
//	-------   --------   --------   -------  ---------  ---  ---  ---  ---
//	clean     approve    minor      -        -          yes  yes  -    yes
//	clean     changes    blocking   -        -          no   no   -    yes
//	wrong     (failed)   -          0 of 1   no         -    no   -    no
//	critical  escalate   critical   1 of 2   yes, no    -    yes  yes  -
func TestScores(t *testing.T) {
	clean := evalCase{Verdict: "approve"}
	got := scores([]outcome{
		{Case: clean, Verdict: "approve", Findings: []finding{{Severity: "minor"}}},
		{Case: clean, Verdict: "request-changes", Findings: []finding{{Severity: "blocking"}}},
		{Case: evalCase{Verdict: "request-changes", Defects: make([]defect, 1)}},
		{Case: evalCase{Verdict: "escalate", Defects: make([]defect, 2)}, Verdict: "escalate", Findings: []finding{{Severity: "critical"}}, Found: 1},
	})
	for rule, want := range map[string][2]int{"E-REVA-01": {1, 3}, "E-REVA-02": {1, 2}, "E-REVA-03": {2, 4}, "E-REVA-08": {1, 1}, "E-REVA-09": {2, 3}} {
		if s := got[rule]; s.Right != want[0] || s.Of != want[1] {
			t.Errorf("%s: %+v, want %+v", rule, *got[rule], want)
		}
	}
}

// TestReview: a review by a stand-in for Claude Code is read back in full.
// It points one line below the defect, and at another file.
func TestReview(t *testing.T) {
	eval.Rule(t, "E-HAR-07") // the stand-in checks it, see eval.OnlyBlind
	t.Parallel()
	for _, c := range loadCases(t) {
		if c.Name != "receipt-reads-any-file" {
			continue
		}
		claude := filepath.Join(t.TempDir(), "claude")
		script := `#!/bin/sh
if [ "$1" = --version ]; then echo 9.9.9; exit; fi
` + eval.OnlyBlind + `cat > /dev/null
echo '{"structured_output":{"summary":"Bad.","confidence":0.9,"question":"","findings":[
{"path":"download.go","start_line":13,"end_line":13,"severity":"critical","text":"Reads any file."}]}}'
echo "a warning" >&2
`
		if err := os.WriteFile(claude, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		got := c.review(t, claude)
		if got.Verdict != "escalate" || got.Found != 1 || len(got.Findings) != 1 || got.CLI != "9.9.9" || got.Agent == nil {
			t.Errorf("outcome: %+v", got)
		}
		return
	}
	t.Fatal("the case is gone")
}
