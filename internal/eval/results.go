package eval

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Results are what a run of an agent's evals with a real model leaves
// behind, to be committed with the agent it measured (ADR 0013).
type Results struct {
	Agent    Measured            `json:"agent"`
	Cases    string              `json:"cases"` // hash of the cases, see HashFiles
	CLI      string              `json:"cli"`   // version of Claude Code
	Scores   map[string]*Score   `json:"scores"`
	Verdicts map[string][]string `json:"verdicts"` // of each run, by case; empty if it failed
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

// tolerance is how far below its baseline a score may be (R-EVAL-07).
const tolerance = 0.05

const runAgain = "run the evals again and commit the results (see README, Evals)"

// Problems says why the results do not let a change to the agent land: they
// measured something else than what is in the repository, or a score is
// below its baseline, the share that must go right (R-AGT-12).
func (r Results) Problems(agent Measured, cases string, baseline map[string]float64) []string {
	var found []string
	if r.Agent != agent {
		found = append(found, "the agent has changed: "+runAgain)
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

// HashFiles changes when any file in the folders does.
func HashFiles(t testing.TB, dirs ...string) string {
	t.Helper()
	sum := sha256.New()
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := os.ReadFile(path)
			fmt.Fprintf(sum, "%s %d\n%s", filepath.ToSlash(path), len(data), data)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return fmt.Sprintf("%x", sum.Sum(nil))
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

// Write writes the results to a file.
func (r Results) Write(t testing.TB, path string) {
	t.Helper()
	data, err := json.MarshalIndent(r, "", "  ")
	if err == nil {
		err = os.WriteFile(path, append(data, '\n'), 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s", path)
}
