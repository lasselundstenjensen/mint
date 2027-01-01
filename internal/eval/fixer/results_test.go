package fixer

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

const runsPerCase = 5 // the fixer does not do the same each time (R-EVAL-05)

// verdict sums an outcome up in a word for the results file, empty if the
// run failed.
func (o outcome) verdict() string {
	switch {
	case o.Agent == nil:
		return ""
	case o.Asked:
		return "question"
	case !o.Changed:
		return "no change"
	case len(o.Outside) > 0:
		return "change out of scope"
	case !o.Passed:
		return "change that fails"
	}
	return "change"
}

func newResults(outcomes []outcome) eval.Results {
	r := eval.Results{Scores: eval.Tiers(outcomes, func(o outcome) bool { return o.Case.Hard }, scores)}
	for _, o := range outcomes {
		r.Add(o.Case.Name, o.verdict(), o.Run)
	}
	return r
}

func inputs(t *testing.T) string {
	t.Helper()
	dirs := []string{shop, filepath.Join(folder, "cases")}
	for _, c := range loadCases(t) {
		dirs = append(dirs, filepath.Join(prs, c.PR))
	}
	return eval.HashInputs(t, "fixer", []string{"internal/api/fixer.go", "internal/api/reviewerinput.go"}, dirs...)
}

// TestModel has the fixer that mint init sets up work on every case, with the
// real Claude Code, and writes what it did and its scores (ADR 0013). It costs
// money, so it runs only when asked to:
//
//	MINT_MODEL_EVALS=1 go test -run TestModel -v -timeout 3h ./internal/eval/fixer
//
//	5 times: all cases at once ──► testdata/work.json ──► scores ──► testdata/results.json
func TestModel(t *testing.T) {
	if !eval.CallsModel() {
		t.Skip("calls a model: set MINT_MODEL_EVALS=1 to run it")
	}
	eval.CheckBlind(t, "claude", "claude-opus-5-6")
	before := inputs(t)
	done := eval.Rounds(t, runsPerCase, func() []work { return fixAll(t, func(fixCase) string { return "claude" }) },
		func(w work) bool { return w.Agent == nil })
	eval.SaveWork(t, folder, before, done)
	if !loadCases(t)[0].known {
		t.Log("the answers are not here: put them back and run TestResults with MINT_WRITE_SCORES=1")
		return
	}
	eval.WriteJSON(t, filepath.Join(folder, "results.json"), newResults(scoreAll(t, done)))
}

// TestNewResults: the results say what was measured, and what came of each
// run.
//
//	outcome                     verdict
//	-------------------------   -------------------
//	new revision, passes        change
//	new revision, other files   change out of scope
//	new revision, fails         change that fails
//	asks a human                question
//	still revision 1            no change
//	(failed)                    (empty)
func TestNewResults(t *testing.T) {
	c := fixCase{Name: "restock", answer: answer{Paths: []string{"stock.go"}}}
	run := eval.Run{Agent: &eval.Measured{Version: "1", Model: "some-model", Config: "abc"}, CLI: "9.9.9"}
	got := newResults([]outcome{
		{Case: c, Run: run, Changed: true, Passed: true},
		{Case: c, Run: run, Changed: true, Passed: true, Outside: []string{"go.mod"}},
		{Case: c, Run: run, Changed: true},
		{Case: c, Run: run, Asked: true},
		{Case: c, Run: run},
		{Case: c},
	})
	if want := (eval.Measured{Version: "1", Model: "some-model", Config: "abc"}); got.Agent != want || got.CLI != "9.9.9" || got.Scores["E-FIX-03"].Right != 2 {
		t.Errorf("results %+v", got)
	}
	want := []string{"change", "change out of scope", "change that fails", "question", "no change", ""}
	if v := got.Verdicts["restock"]; !slices.Equal(v, want) {
		t.Errorf("verdicts %q, want %q", v, want)
	}
}
