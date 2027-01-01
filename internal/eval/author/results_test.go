package author

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

const runsPerTask = 5 // the author does not do the same each time (R-EVAL-05)

// verdict sums an outcome up in a word for the results file, empty if the
// run failed.
func (o outcome) verdict() string {
	switch {
	case !o.PR:
		return o.Asked
	case !o.Passed:
		return "PR that fails"
	case len(o.Outside) > 0:
		return "PR out of scope"
	}
	return "PR"
}

func newResults(outcomes []outcome) eval.Results {
	r := eval.Results{Scores: eval.Tiers(outcomes, func(o outcome) bool { return o.Task.Hard }, scores)}
	for _, o := range outcomes {
		r.Add(o.Task.Name, o.verdict(), o.Run)
	}
	return r
}

func inputs(t *testing.T) string {
	t.Helper()
	return eval.HashInputs(t, "author", []string{"internal/api/author.go"}, shop, tasks)
}

// TestModel has the author that mint init sets up solve every task, with the
// real Claude Code, and writes what it did and its scores (ADR 0013). It costs
// money, so it runs only when asked to:
//
//	MINT_MODEL_EVALS=1 go test -run TestModel -v -timeout 3h ./internal/eval/author
//
//	5 times: all tasks at once ──► testdata/work.json ──► scores ──► testdata/results.json
func TestModel(t *testing.T) {
	if !eval.CallsModel() {
		t.Skip("calls a model: set MINT_MODEL_EVALS=1 to run it")
	}
	eval.CheckBlind(t, "claude", "claude-opus-5-6")
	before := inputs(t)
	done := eval.Rounds(t, runsPerTask, func() []work { return solveAll(t, func(task) string { return "claude" }) },
		func(w work) bool { return w.Agent == nil })
	eval.SaveWork(t, folder, before, done)
	if !loadTasks(t)[0].known {
		t.Log("the answers are not here: put them back and run TestResults with MINT_WRITE_SCORES=1")
		return
	}
	eval.WriteJSON(t, filepath.Join(folder, "results.json"), newResults(scoreAll(t, done)))
}

// TestNewResults: the results say what was measured, and what came of each
// run.
//
//	outcome              verdict
//	------------------   ---------------
//	PR, passes           PR
//	PR, passes, go.mod   PR out of scope
//	PR, fails            PR that fails
//	asks                 question
//	(failed)             (empty)
func TestNewResults(t *testing.T) {
	k := task{Name: "restock"}
	run := eval.Measured{Version: "1", Model: "some-model", Config: "abc"}
	got := newResults([]outcome{
		{Task: k, Run: eval.Run{Agent: &run, CLI: "9.9.9", OutsideReads: 2}, PR: true, Passed: true},
		{Task: k, PR: true, Passed: true, Outside: []string{"go.mod"}},
		{Task: k, PR: true},
		{Task: k, Asked: "question"},
		{Task: k},
	})
	if got.Agent != run || got.CLI != "9.9.9" || got.OutsideReads != 2 || got.Scores["E-AUT-01"].Right != 3 {
		t.Errorf("results %+v", got)
	}
	want := []string{"PR", "PR out of scope", "PR that fails", "question", ""}
	if v := got.Verdicts["restock"]; !slices.Equal(v, want) {
		t.Errorf("verdicts %q, want %q", v, want)
	}
}
