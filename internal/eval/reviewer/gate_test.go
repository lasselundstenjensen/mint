package reviewer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

const (
	// baselineFile holds the share that must go right, by rule ID. It
	// changes only through a PR (R-EVAL-04).
	baselineFile = "testdata/baseline.json"
	// tolerance is how far below its baseline a score may be (R-EVAL-07).
	tolerance = 0.05
)

const runAgain = "run the evals again and commit the results (see README, Evals)"

// problems says why results do not let a change to the agent land: they
// measured something else than what is in the repository, or a score is too
// low (R-AGT-12).
func (r results) problems(agent measured, cases string, baseline map[string]float64) []string {
	var found []string
	if r.Agent != agent {
		found = append(found, "the reviewer agent has changed: "+runAgain)
	}
	if r.Cases != cases {
		found = append(found, "the cases have changed: "+runAgain)
	}
	for rule, want := range baseline {
		got := r.Scores[rule]
		switch {
		case got == nil || got.Of == 0:
			found = append(found, rule+" has no score: "+runAgain)
		case float64(got.Right)/float64(got.Of) < want-tolerance:
			found = append(found, fmt.Sprintf("%s: %d of %d is below the baseline of %v", rule, got.Right, got.Of, want))
		}
	}
	slices.Sort(found)
	return found
}

func readJSON(t *testing.T, path string, into any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, into)
	}
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// standIn is a stand-in for Claude Code that finds nothing wrong.
func standIn(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "claude")
	script := "#!/bin/sh\n" + `if [ "$1" = --version ]; then echo 9.9.9; exit; fi
cat > /dev/null
echo '{"structured_output":{"summary":"Fine.","confidence":0.9,"question":"","findings":[]}}'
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
	if _, err := os.Stat(resultsFile); os.IsNotExist(err) {
		t.Skip("no results yet: the gate starts with the first ones")
	}
	var r results
	readJSON(t, resultsFile, &r)
	var baseline map[string]float64
	readJSON(t, baselineFile, &baseline)
	// A run with a stand-in tells which agent mint would start.
	run := loadCases(t)[0].review(t, standIn(t)).Agent
	for _, p := range r.problems(measured{run.Version, run.Model, run.Config}, hashCases(t), baseline) {
		t.Error(p)
	}
}

// TestGate: a changed agent lands only with results of its own that are not
// below the baseline.
//
//	results                         problems
//	-----------------------------   ------------------
//	at the baseline of 0.8          none
//	0.76, within the tolerance      none
//	0.72                            below the baseline
//	of another agent                agent has changed
//	of other cases                  cases have changed
//	without the rule                no score
func TestGate(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-HAR-05")
	now := measured{Version: "2", Model: "some-model", Config: "abc"}
	with := func(right int) results {
		return results{Agent: now, Cases: "cases", Scores: map[string]*score{"E-REVA-03": {right, 25}}}
	}
	other, moved, empty := with(20), with(20), with(20)
	other.Agent.Config = "before"
	moved.Cases = "before"
	empty.Scores = nil
	for name, c := range map[string]struct {
		results results
		want    string // empty for no problem
	}{
		"at the baseline":      {with(20), ""},
		"within the tolerance": {with(19), ""},
		"too low":              {with(18), "E-REVA-03: 18 of 25 is below the baseline of 0.8"},
		"another agent":        {other, "the reviewer agent has changed"},
		"other cases":          {moved, "the cases have changed"},
		"no score":             {empty, "E-REVA-03 has no score"},
	} {
		got := c.results.problems(now, "cases", map[string]float64{"E-REVA-03": 0.8})
		if c.want == "" && len(got) > 0 || c.want != "" && (len(got) != 1 || !strings.HasPrefix(got[0], c.want)) {
			t.Errorf("%s: problems %q, want %q", name, got, c.want)
		}
	}
}
