package reviewer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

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

// TestResults is the gate for changes to the reviewer agent, its cases and their
// scoring. It calls no model: see eval.Gate.
func TestResults(t *testing.T) {
	eval.Rule(t, "E-HAR-08")
	// A run with a stand-in tells which agent mint would start.
	run := loadCases(t)[0].review(t, standIn(t)).Agent
	var names []string
	for _, c := range loadCases(t) {
		names = append(names, c.Name)
	}
	eval.Gate(t, folder, *run, inputs(t), names, runsPerCase, func(done []work) eval.Results { return newResults(scoreAll(t, done)) })
}
