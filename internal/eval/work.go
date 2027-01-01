package eval

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

// Work is what an agent did in its evals with a real model, to be committed
// with the agent (ADR 0013). W is the work of one run.
type Work[W any] struct {
	Inputs string `json:"inputs"` // see HashInputs
	Runs   []W    `json:"runs"`
}

// Files of an agent's evals, next to its cases.
const (
	workFile     = "work.json"
	resultsFile  = "results.json"
	baselineFile = "baseline.json" // the share that must go right, by rule; changes only through a PR (R-EVAL-04)
)

// writeScores is set to write the results file after a change to the
// scoring or to the expected results. That needs no model.
const writeScores = "MINT_WRITE_SCORES"

// Gate lets a change to an agent, its cases or their scoring pass only with
// work that fits it and is good enough (R-AGT-12). It calls no model: now is
// the agent that mint would start, and each of the cases has to be run a
// number of times.
//
//	work.json ──► by this agent, on these inputs? ──► score ──► same as results.json?
//	                                                     └────► not below baseline.json?
func Gate[W any](t *testing.T, folder string, now Measured, inputs string, cases []string, runs int, score func([]W) Results) {
	t.Helper()
	for _, problem := range problems(t, folder, now, inputs, cases, runs, score) {
		t.Error(problem)
	}
}

func problems[W any](t testing.TB, folder string, now Measured, inputs string, cases []string, runs int, score func([]W) Results) []string {
	t.Helper()
	var work Work[W]
	ReadJSON(t, filepath.Join(folder, workFile), &work)
	got := score(work.Runs)
	if os.Getenv(writeScores) != "" {
		WriteJSON(t, filepath.Join(folder, resultsFile), got)
	}
	var written Results
	ReadJSON(t, filepath.Join(folder, resultsFile), &written)
	var baseline map[string]float64
	ReadJSON(t, filepath.Join(folder, baselineFile), &baseline)

	found := got.lowScores(baseline)
	if !reflect.DeepEqual(got, written) {
		found = append(found, fmt.Sprintf("%s does not follow from %s: run this test with %s=1 and commit it", resultsFile, workFile, writeScores))
	}
	const runAgain = ": run the evals again and commit what they write (see README, Evals)"
	if got.Agent != now {
		found = append(found, "the agent has changed"+runAgain)
	}
	if work.Inputs != inputs {
		found = append(found, "what the agent is given in its evals has changed"+runAgain)
	}
	for _, name := range cases {
		if n := len(got.Verdicts[name]); n != runs {
			found = append(found, fmt.Sprintf("%s was run %d times, want %d%s", name, n, runs, runAgain))
		}
	}
	return found
}

// SaveWork writes the work of all runs, before anything scores it.
func SaveWork[W any](t testing.TB, folder, inputs string, runs []W) {
	t.Helper()
	WriteJSON(t, filepath.Join(folder, workFile), Work[W]{Inputs: inputs, Runs: runs})
}

// HashInputs changes when something does that decides what an agent is given
// in its evals: a file about the cases or their project, the form of its
// answer, or mint's code that starts it and writes its input. It leaves out
// the expected results, and comments in the code.
func HashInputs(t testing.TB, agent string, code []string, dirs ...string) string {
	t.Helper()
	mod, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(string(mod))
	sum := sha256.New()
	add := func(name string, data []byte) { fmt.Fprintf(sum, "%s %d\n%s", filepath.ToSlash(name), len(data), data) }
	for _, name := range append([]string{"internal/runner/claude.go"}, code...) {
		add(name, withoutComments(t, filepath.Join(root, name)))
	}
	form, err := os.ReadFile(filepath.Join(root, "schema", agent+".schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	add("schema", form)
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				if err == nil && d.Name() == "answer" {
					return fs.SkipDir
				}
				return err
			}
			name, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			add(name, data)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return fmt.Sprintf("%x", sum.Sum(nil))
}

func withoutComments(t testing.TB, file string) []byte {
	t.Helper()
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var scan scanner.Scanner
	fset := token.NewFileSet()
	scan.Init(fset.AddFile(file, -1, len(src)), src, nil, 0) // 0: skip comments
	var code bytes.Buffer
	for {
		_, tok, text := scan.Scan()
		if tok == token.EOF {
			return code.Bytes()
		}
		if text == "\n" {
			text = ";" // the end of a line, or its last semicolon
		}
		fmt.Fprintln(&code, tok, text)
	}
}

// Rounds has an agent work on all cases again and again, and returns the
// work of all runs. It gives up if nothing of the first round succeeds.
func Rounds[W any](t *testing.T, rounds int, all func() []W, failed func(W) bool) []W {
	t.Helper()
	var done []W
	for n := range rounds {
		round := all()
		if n == 0 && !slices.ContainsFunc(round, func(w W) bool { return !failed(w) }) {
			t.Fatal("every run failed: is Claude Code installed and signed in?")
		}
		done = append(done, round...)
	}
	return done
}
