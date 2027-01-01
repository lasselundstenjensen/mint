package author

import (
	"os"
	"slices"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

const (
	resultsFile = "testdata/results.json"
	runsPerTask = 5 // the author does not do the same each time (R-EVAL-05)
)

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

func newResults(t *testing.T, outcomes []outcome) eval.Results {
	t.Helper()
	r := eval.Results{Cases: eval.HashFiles(t, shop, "testdata/tasks"), Scores: scores(outcomes), Verdicts: map[string][]string{}}
	for _, o := range outcomes {
		r.Verdicts[o.Task.Name] = append(r.Verdicts[o.Task.Name], o.verdict())
		if o.Agent != nil {
			r.Agent, r.CLI = measured(o.Agent), o.CLI
		}
	}
	return r
}

func measured(run *api.AgentRun) eval.Measured {
	return eval.Measured{Version: run.Version, Model: run.Model, Config: run.Config}
}

// TestModel has the author that mint init sets up solve every task, with the
// real Claude Code, and writes the results file (ADR 0013). It costs money,
// so it runs only when asked to:
//
//	MINT_MODEL_EVALS=1 go test -run TestModel -v -timeout 3h ./internal/eval/author
//
//	5 times: all tasks at once ──► work ──► scores ──► testdata/results.json
func TestModel(t *testing.T) {
	if os.Getenv("MINT_MODEL_EVALS") == "" {
		t.Skip("calls a model: set MINT_MODEL_EVALS=1 to run it")
	}
	var done []work
	for n := range runsPerTask {
		failed := 0
		round := solveAll(t, func(task) string { return "claude" })
		for _, w := range round {
			if w.Agent == nil {
				failed++
			}
		}
		if n == 0 && failed == len(round) {
			t.Fatal("every run failed: is Claude Code installed and signed in?")
		}
		done = append(done, round...)
	}
	outcomes := scoreAll(t, done)
	for _, o := range outcomes {
		t.Logf("%s: %q, files out of scope: %q", o.Task.Name, o.verdict(), o.Outside)
	}
	newResults(t, outcomes).Write(t, resultsFile)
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
	run := api.AgentRun{Version: "1", Model: "some-model", Config: "abc"}
	got := newResults(t, []outcome{
		{Task: k, PR: true, Passed: true, Agent: &run, CLI: "9.9.9"},
		{Task: k, PR: true, Passed: true, Outside: []string{"go.mod"}},
		{Task: k, PR: true},
		{Task: k, Asked: "question"},
		{Task: k},
	})
	if got.Agent != measured(&run) || got.CLI != "9.9.9" || got.Scores["E-AUT-01"].Right != 3 {
		t.Errorf("results %+v", got)
	}
	want := []string{"PR", "PR out of scope", "PR that fails", "question", ""}
	if v := got.Verdicts["restock"]; !slices.Equal(v, want) {
		t.Errorf("verdicts %q, want %q", v, want)
	}
}
