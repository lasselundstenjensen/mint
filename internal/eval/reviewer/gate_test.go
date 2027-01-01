package reviewer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// baselineFile holds the share that must go right, by rule ID. It changes
// only through a PR (R-EVAL-04).
var baselineFile = filepath.Join(folder, "baseline.json")

// standIn is a stand-in for Claude Code that finds nothing wrong.
func standIn(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "claude")
	script := "#!/bin/sh\n" + `if [ "$1" = --version ]; then echo 9.9.9; exit; fi
` + eval.OnlyBlind + `cat > /dev/null
echo '{"type":"result","structured_output":{"summary":"Fine.","confidence":0.9,"question":"","findings":[]}}'
`
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestResults is the gate for changes to the reviewer agent (ADR 0013). It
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
	run := loadCases(t)[0].review(t, standIn(t)).Agent
	for _, p := range r.Problems(*run, hashCases(t), baseline) {
		t.Error(p)
	}
}
