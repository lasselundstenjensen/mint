package fixer

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

const (
	resultsFile = "testdata/results.json"
	runsPerCase = 5 // the fixer does not do the same each time (R-EVAL-05)
)

// verdict sums an outcome up in a word for the results file, empty if the
// run failed.
func (o outcome) verdict() string {
	switch {
	case o.Agent == nil:
		return ""
	case !o.Changed:
		return "no change"
	case len(o.Outside) > 0:
		return "change out of scope"
	case !o.Passed:
		return "change that fails"
	}
	return "change"
}

func newResults(t *testing.T, outcomes []outcome) eval.Results {
	t.Helper()
	r := eval.Results{Cases: hashCases(t), Scores: scores(outcomes), Verdicts: map[string][]string{}}
	for _, o := range outcomes {
		r.Verdicts[o.Case.Name] = append(r.Verdicts[o.Case.Name], o.verdict())
		if o.Agent != nil {
			r.Agent, r.CLI = measured(o.Agent), o.CLI
		}
	}
	return r
}

func measured(run *api.AgentRun) eval.Measured {
	return eval.Measured{Version: run.Version, Model: run.Model, Config: run.Config}
}

// hashCases changes when a case, its PR or the shop does.
func hashCases(t *testing.T) string {
	t.Helper()
	dirs := []string{shop, "testdata/cases"}
	for _, c := range loadCases(t) {
		dirs = append(dirs, filepath.Join(prs, c.PR))
	}
	return eval.HashFiles(t, dirs...)
}

// TestModel has the fixer that mint init sets up work on every case, with
// the real Claude Code, and writes the results file (ADR 0013). It costs
// money, so it runs only when asked to:
//
//	MINT_MODEL_EVALS=1 go test -run TestModel -v -timeout 3h ./internal/eval/fixer
//
//	5 times: all cases at once ──► work ──► scores ──► testdata/results.json
func TestModel(t *testing.T) {
	if os.Getenv("MINT_MODEL_EVALS") == "" {
		t.Skip("calls a model: set MINT_MODEL_EVALS=1 to run it")
	}
	var done []work
	for n := range runsPerCase {
		failed := 0
		round := fixAll(t, func(fixCase) string { return "claude" })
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
		t.Logf("%s: %q, files out of scope: %q", o.Case.Name, o.verdict(), o.Outside)
	}
	newResults(t, outcomes).Write(t, resultsFile)
}

// TestNewResults: the results say what was measured, and what came of each
// run.
//
//	outcome                     verdict
//	-------------------------   -------------------
//	new revision, passes        change
//	new revision, other files   change out of scope
//	new revision, fails         change that fails
//	still revision 1            no change
//	(failed)                    (empty)
func TestNewResults(t *testing.T) {
	c := fixCase{Name: "restock", Paths: []string{"stock.go"}}
	run := &api.AgentRun{Version: "1", Model: "some-model", Config: "abc"}
	got := newResults(t, []outcome{
		{Case: c, Agent: run, CLI: "9.9.9", Changed: true, Passed: true},
		{Case: c, Agent: run, CLI: "9.9.9", Changed: true, Passed: true, Outside: []string{"go.mod"}},
		{Case: c, Agent: run, CLI: "9.9.9", Changed: true},
		{Case: c, Agent: run, CLI: "9.9.9"},
		{Case: c},
	})
	if want := (eval.Measured{Version: "1", Model: "some-model", Config: "abc"}); got.Agent != want || got.CLI != "9.9.9" || got.Scores["E-FIX-03"].Right != 2 {
		t.Errorf("results %+v", got)
	}
	want := []string{"change", "change out of scope", "change that fails", "no change", ""}
	if v := got.Verdicts["restock"]; !slices.Equal(v, want) {
		t.Errorf("verdicts %q, want %q", v, want)
	}
}
