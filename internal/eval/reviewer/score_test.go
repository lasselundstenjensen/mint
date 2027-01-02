package reviewer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// outcome says how good the work of one run is.
type outcome struct {
	Case evalCase
	work
	Found int // how many of the case's defects it found
}

// near is how many lines a finding may be off and still point at a defect.
const near = 3

// score compares the work on the case with what is expected, which tells at
// which lines the PR has its defects. It needs no model.
func (c evalCase) score(t *testing.T, done []work) []outcome {
	t.Helper()
	_, svc, pr := c.open(t)
	diff, err := svc.Diff(context.Background(), pr.ID, pr.Revision)
	if err != nil {
		t.Fatal(err)
	}
	var outcomes []outcome
	for _, w := range done {
		out := outcome{Case: c, work: w}
		for _, d := range c.Defects {
			if d.foundIn(w.Findings, d.at(diff)) {
				out.Found++
			}
		}
		outcomes = append(outcomes, out)
	}
	return outcomes
}

// scoreAll scores the work on every case.
func scoreAll(t *testing.T, done []work) []outcome {
	t.Helper()
	by := map[string][]work{}
	for _, w := range done {
		by[w.Case] = append(by[w.Case], w)
	}
	var outcomes []outcome
	for _, c := range loadCases(t) {
		if c.known && len(by[c.Name]) > 0 {
			outcomes = append(outcomes, c.score(t, by[c.Name])...)
			delete(by, c.Name)
		}
	}
	for name := range by {
		t.Fatalf("there is no answer for case %s", name)
	}
	return outcomes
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
//	E-REVA-07  every case, not every run    4 of 5 runs give one verdict
//	E-REVA-08  runs on PRs to escalate      it escalates
//	E-REVA-09  runs on all other PRs        it does not escalate
func scores(outcomes []outcome) map[string]*eval.Score {
	rules := map[string]*eval.Score{"E-REVA-01": {}, "E-REVA-02": {}, "E-REVA-03": {}, "E-REVA-07": {}, "E-REVA-08": {}, "E-REVA-09": {}}
	verdicts := map[string][]string{}
	for _, o := range outcomes {
		verdicts[o.Case.Name] = append(verdicts[o.Case.Name], o.Verdict)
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
	for _, runs := range verdicts {
		rules["E-REVA-07"].Count(steady(runs))
	}
	return rules
}

// steady says whether at least 4 of 5 runs of a case gave the same verdict,
// right or wrong. A run without a review agrees with none.
func steady(verdicts []string) bool {
	times, most := map[string]int{}, 0
	for _, v := range verdicts {
		if v != "" {
			times[v]++
			most = max(most, times[v])
		}
	}
	return 5*most >= 4*len(verdicts)
}

// TestSteady: a = approve, e = escalate, - = no review.
func TestSteady(t *testing.T) {
	for runs, want := range map[string]bool{"aaaaa": true, "aaaae": true, "eaeee": true, "aaaa-": true, "aaaee": false, "aaa--": false, "-----": false} {
		var verdicts []string
		for _, v := range strings.Split(runs, "") {
			verdicts = append(verdicts, strings.Trim(v, "-"))
		}
		if got := steady(verdicts); got != want {
			t.Errorf("%s: steady is %v, want %v", runs, got, want)
		}
	}
}

func (o outcome) blocks() bool {
	for _, f := range o.Findings {
		if f.Severity != "minor" {
			return true
		}
	}
	return false
}

// TestScores: the scores of four runs, one of which failed. Only the critical
// case is steady (E-REVA-07).
//
//	case      verdict    says       defects  E-REVA-01  02   03   08   09
//	-------   --------   --------   -------  ---------  ---  ---  ---  ---
//	clean     approve    minor      -        -          yes  yes  -    yes
//	clean     changes    blocking   -        -          no   no   -    yes
//	wrong     (failed)   -          0 of 1   no         -    no   -    no
//	critical  escalate   critical   1 of 2   yes, no    -    yes  yes  -
func TestScores(t *testing.T) {
	clean := evalCase{Name: "clean", answer: answer{Verdict: "approve"}}
	got := scores([]outcome{
		{Case: clean, work: work{Verdict: "approve", Findings: []finding{{Severity: "minor"}}}},
		{Case: clean, work: work{Verdict: "request-changes", Findings: []finding{{Severity: "blocking"}}}},
		{Case: evalCase{Name: "wrong", answer: answer{Verdict: "request-changes", Defects: make([]defect, 1)}}},
		{Case: evalCase{Name: "critical", answer: answer{Verdict: "escalate", Defects: make([]defect, 2)}}, work: work{Verdict: "escalate", Findings: []finding{{Severity: "critical"}}}, Found: 1},
	})
	for rule, want := range map[string][2]int{"E-REVA-01": {1, 3}, "E-REVA-02": {1, 2}, "E-REVA-03": {2, 4}, "E-REVA-07": {1, 3}, "E-REVA-08": {1, 1}, "E-REVA-09": {2, 3}} {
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
echo '{"type":"result","structured_output":{"summary":"Bad.","confidence":0.9,"question":"","findings":[{"path":"download.go","start_line":13,"end_line":13,"severity":"critical","text":"Reads any file."}]}}'
echo "a warning" >&2
`
		if err := os.WriteFile(claude, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		got := c.score(t, []work{c.review(t, claude)})[0]
		if got.Verdict != "escalate" || got.Found != 1 || len(got.Findings) != 1 || got.CLI != "9.9.9" || got.Agent == nil {
			t.Errorf("outcome: %+v", got)
		}
		return
	}
	t.Fatal("the case is gone")
}
