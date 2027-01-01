package reviewer

import (
	"path/filepath"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

const runsPerCase = 5 // the reviewer does not say the same each time (R-EVAL-05)

func newResults(outcomes []outcome) eval.Results {
	r := eval.Results{Scores: eval.Tiers(outcomes, func(o outcome) bool { return o.Case.Hard }, scores)}
	for _, o := range outcomes {
		r.Add(o.Case.Name, o.work.Verdict, o.Run)
	}
	return r
}

func inputs(t *testing.T) string {
	t.Helper()
	return eval.HashInputs(t, "reviewer", []string{"internal/api/reviewerinput.go"}, shop, cases)
}

// TestModel has the reviewer that mint init sets up look at every PR, with the
// real Claude Code, and writes what it did and its scores (ADR 0013). It costs
// money, so it runs only when asked to:
//
//	MINT_MODEL_EVALS=1 go test -run TestModel -v -timeout 3h ./internal/eval/reviewer
//
//	5 times: each case ──► testdata/work.json ──► scores ──► testdata/results.json
func TestModel(t *testing.T) {
	if !eval.CallsModel() {
		t.Skip("calls a model: set MINT_MODEL_EVALS=1 to run it")
	}
	eval.CheckBlind(t, "claude", "claude-opus-5-6")
	before := inputs(t)
	done := eval.Rounds(t, runsPerCase, func() []work { return reviewAll(t) },
		func(w work) bool { return w.Agent == nil })
	eval.SaveWork(t, folder, before, done)
	if !loadCases(t)[0].known {
		t.Log("the answers are not here: put them back and run TestResults with MINT_WRITE_SCORES=1")
		return
	}
	eval.WriteJSON(t, filepath.Join(folder, "results.json"), newResults(scoreAll(t, done)))
}

// reviewAll has the reviewer look at every case once.
func reviewAll(t *testing.T) []work {
	t.Helper()
	var done []work
	for _, c := range loadCases(t) {
		done = append(done, c.review(t, "claude"))
	}
	return done
}

// TestNewResults: the results say what was measured, and a run without a
// review stays visible.
func TestNewResults(t *testing.T) {
	c := evalCase{Name: "clean", answer: answer{Verdict: "approve"}}
	run := eval.Measured{Version: "1", Model: "some-model", Config: "abc"}
	got := newResults([]outcome{{Case: c, work: work{Run: eval.Run{Agent: &run, CLI: "9.9.9"}, Verdict: "approve"}}, {Case: c}})
	if got.Agent != run || got.CLI != "9.9.9" {
		t.Errorf("measured %+v with %s", got.Agent, got.CLI)
	}
	if v := got.Verdicts["clean"]; len(v) != 2 || v[0] != "approve" || v[1] != "" || *got.Scores["E-REVA-03"] != (eval.Score{Right: 1, Of: 2}) {
		t.Errorf("verdicts %q, scores %+v", v, got.Scores)
	}
}
