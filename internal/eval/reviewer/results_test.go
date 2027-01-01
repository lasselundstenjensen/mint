package reviewer

import (
	"os"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

const (
	resultsFile = "testdata/results.json"
	runsPerCase = 5 // the reviewer does not say the same each time (R-EVAL-05)
)

func newResults(t *testing.T, outcomes []outcome) eval.Results {
	t.Helper()
	r := eval.Results{Cases: hashCases(t), Scores: scores(outcomes), Verdicts: map[string][]string{}}
	for _, o := range outcomes {
		r.Verdicts[o.Case.Name] = append(r.Verdicts[o.Case.Name], o.Verdict)
		if o.Agent != nil {
			r.Agent = measured(o.Agent)
			r.CLI = o.CLI
		}
	}
	return r
}

func hashCases(t *testing.T) string { return eval.HashFiles(t, "testdata/shop", "testdata/cases") }

func measured(run *api.AgentRun) eval.Measured {
	return eval.Measured{Version: run.Version, Model: run.Model, Config: run.Config}
}

// TestModel runs the reviewer that mint init sets up, with the real Claude
// Code, on every case and writes the results file (ADR 0013). It costs
// money, so it runs only when asked to:
//
//	MINT_MODEL_EVALS=1 go test -run TestModel -v -timeout 3h ./internal/eval/reviewer
//
//	each case, 5 times ──► outcomes ──► scores ──► testdata/results.json
func TestModel(t *testing.T) {
	if os.Getenv("MINT_MODEL_EVALS") == "" {
		t.Skip("calls a model: set MINT_MODEL_EVALS=1 to run it")
	}
	var outcomes []outcome
	reviews := 0
	for _, c := range loadCases(t) {
		for n := range runsPerCase {
			o := c.review(t, "claude")
			t.Logf("%s, run %d: %q, want %q, %d of %d defects found", c.Name, n+1, o.Verdict, c.Verdict, o.Found, len(c.Defects))
			if o.Verdict != "" {
				reviews++
			} else if reviews == 0 {
				t.Fatal("the first run gave no review: is Claude Code installed and signed in?")
			}
			outcomes = append(outcomes, o)
		}
	}
	newResults(t, outcomes).Write(t, resultsFile)
}

// TestNewResults: the results say what was measured, and a run without a
// review stays visible.
func TestNewResults(t *testing.T) {
	c := evalCase{Name: "clean", Verdict: "approve"}
	run := api.AgentRun{Version: "1", Model: "some-model", Config: "abc"}
	got := newResults(t, []outcome{{Case: c, Verdict: "approve", Agent: &run, CLI: "9.9.9"}, {Case: c}})
	if got.Agent != measured(&run) || got.CLI != "9.9.9" || len(got.Cases) != 64 {
		t.Errorf("measured %+v with %s on cases %s", got.Agent, got.CLI, got.Cases)
	}
	if v := got.Verdicts["clean"]; len(v) != 2 || v[0] != "approve" || v[1] != "" || *got.Scores["E-REVA-03"] != (eval.Score{Right: 1, Of: 2}) {
		t.Errorf("verdicts %q, scores %+v", v, got.Scores)
	}
}
