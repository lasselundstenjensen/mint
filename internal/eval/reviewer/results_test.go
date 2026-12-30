package reviewer

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

const (
	resultsFile = "testdata/results.json"
	runsPerCase = 5 // the reviewer does not say the same each time (R-EVAL-05)
)

// results is what a run of the evals leaves behind, to be committed with
// the agent it measured (ADR 0013).
type results struct {
	Agent    measured            `json:"agent"`
	Cases    string              `json:"cases"` // hash of testdata/shop and testdata/cases
	CLI      string              `json:"cli"`   // version of Claude Code
	Scores   map[string]*score   `json:"scores"`
	Verdicts map[string][]string `json:"verdicts"` // of each run, by case; empty if it gave no review
}

type measured struct {
	Version string `json:"version"`
	Model   string `json:"model"`
	Config  string `json:"config"` // hash of its config and prompt
}

func newResults(t *testing.T, outcomes []outcome) results {
	t.Helper()
	r := results{Cases: hashCases(t), Scores: scores(outcomes), Verdicts: map[string][]string{}}
	for _, o := range outcomes {
		r.Verdicts[o.Case.Name] = append(r.Verdicts[o.Case.Name], o.Verdict)
		if o.Agent != nil {
			r.Agent = measured{o.Agent.Version, o.Agent.Model, o.Agent.Config}
			r.CLI = o.CLI
		}
	}
	return r
}

// hashCases changes when any file of the cases or their project does.
func hashCases(t *testing.T) string {
	t.Helper()
	sum := sha256.New()
	for _, dir := range []string{"testdata/shop", "testdata/cases"} {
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
	data, err := json.MarshalIndent(newResults(t, outcomes), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(resultsFile, append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s", filepath.Join(eval.Root(t), "internal/eval/reviewer", resultsFile))
}

// TestNewResults: the results say what was measured, and a run without a
// review stays visible.
func TestNewResults(t *testing.T) {
	c := evalCase{Name: "clean", Verdict: "approve"}
	run := api.AgentRun{Version: "1", Model: "some-model", Config: "abc"}
	got := newResults(t, []outcome{{Case: c, Verdict: "approve", Agent: &run, CLI: "9.9.9"}, {Case: c}})
	if got.Agent != (measured{"1", "some-model", "abc"}) || got.CLI != "9.9.9" || len(got.Cases) != 64 {
		t.Errorf("measured %+v with %s on cases %s", got.Agent, got.CLI, got.Cases)
	}
	if v := got.Verdicts["clean"]; len(v) != 2 || v[0] != "approve" || v[1] != "" || *got.Scores["E-REVA-03"] != (score{1, 2}) {
		t.Errorf("verdicts %q, scores %+v", v, got.Scores)
	}
}
