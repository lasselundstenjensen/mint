package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
)

// Results are the scores of the work that agents did in their evals, to be
// read by people. They follow from that work, see Gate.
type Results struct {
	Agent        Measured            `json:"agent"`
	CLI          string              `json:"cli"` // version of Claude Code
	Scores       map[string]*Score   `json:"scores"`
	OutsideReads int                 `json:"outside_reads"` // in all runs, see Run
	Verdicts     map[string][]string `json:"verdicts"`      // of each run, by case; empty if it failed
}

// Add counts one more run of a case.
func (r *Results) Add(name, verdict string, run Run) {
	if r.Verdicts == nil {
		r.Verdicts = map[string][]string{}
	}
	r.Verdicts[name] = append(r.Verdicts[name], verdict)
	r.OutsideReads += run.OutsideReads
	if run.Agent != nil {
		r.Agent, r.CLI = *run.Agent, run.CLI
	}
}

// Measured says which agent was measured.
type Measured struct {
	Version string `json:"version"`
	Model   string `json:"model"`
	Config  string `json:"config"` // hash of its config and prompt
}

// Score is how often something went right.
type Score struct {
	Right int `json:"right"`
	Of    int `json:"of"`
}

// Count counts one more, which went right or not.
func (s *Score) Count(right bool) {
	s.Of++
	if right {
		s.Right++
	}
}

// Tiers scores the hard cases apart from the others, so that easy cases do
// not hide how an agent does on hard ones. hard tells them apart.
//
//	outcomes ──► others ──► "E-AUT-01"
//	        └──► hard   ──► "E-AUT-01 hard"
func Tiers[O any](outcomes []O, hard func(O) bool, scores func([]O) map[string]*Score) map[string]*Score {
	var others, hards []O
	for _, o := range outcomes {
		if hard(o) {
			hards = append(hards, o)
		} else {
			others = append(others, o)
		}
	}
	all := scores(others)
	for rule, score := range scores(hards) {
		if score.Of > 0 {
			all[rule+" hard"] = score
		}
	}
	return all
}

// tolerance is how far below its baseline a score may be (R-EVAL-07).
const tolerance = 0.05

// lowScores says which scores are missing or below their baseline, the
// share that must go right (R-AGT-12).
func (r Results) lowScores(baseline map[string]float64) []string {
	var found []string
	for rule, want := range baseline {
		got := r.Scores[rule]
		switch {
		case got == nil || got.Of == 0:
			found = append(found, rule+" has no score")
		case float64(got.Right)/float64(got.Of) < want-tolerance:
			found = append(found, fmt.Sprintf("%s: %d of %d is below the baseline of %v", rule, got.Right, got.Of, want))
		}
	}
	slices.Sort(found)
	return found
}

// ReadJSON reads a JSON file, such as committed results or baselines.
func ReadJSON(t testing.TB, path string, into any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, into)
	}
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// WriteJSON writes a file that ReadJSON reads.
func WriteJSON(t testing.TB, path string, from any) {
	t.Helper()
	data, err := json.MarshalIndent(from, "", "  ")
	if err == nil {
		err = os.WriteFile(path, append(data, '\n'), 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s", path)
}
