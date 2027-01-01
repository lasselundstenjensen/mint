package fixer

import (
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// baselineFile holds the share that must go right, by rule ID. It changes
// only through a PR (R-EVAL-04).
const baselineFile = "testdata/baseline.json"

// TestResults is the gate for changes to the fixer agent (ADR 0013). It
// calls no model: it compares the committed results with the repository.
//
//	results.json ──► measured this agent, on these cases? ──► not below baseline.json?
func TestResults(t *testing.T) {
	t.Parallel()
	var r eval.Results
	eval.ReadJSON(t, resultsFile, &r)
	var baseline map[string]float64
	eval.ReadJSON(t, baselineFile, &baseline)
	// A run with a stand-in tells which agent mint would start.
	c := loadCases(t)[0]
	run := c.fix(t, c.goodFixer(t)).Agent
	for _, p := range r.Problems(measured(run), hashCases(t), baseline) {
		t.Error(p)
	}
}
