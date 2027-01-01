package fixer

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestMain sends the logs of every test run to mint.test.log (R-CLI-10).
func TestMain(m *testing.M) {
	os.Exit(eval.RunLogged(m, api.TestLogFile))
}

// The project and the PRs are those of the reviewer's evals.
const (
	shop = "../reviewer/testdata/shop"
	prs  = "../reviewer/testdata/cases"
)

// fixCase is a review of a PR and what a good fixer may change for it.
type fixCase struct {
	Name     string    `yaml:"-"` // of its folder
	PR       string    // folder in prs, the case's own name if empty
	Comments []comment // what the review says
	Paths    []string  // files that the fix may change, none if the comments are wrong
}

// comment is on a line of the PR.
type comment struct {
	Path string
	Line string // its text, without indentation
	Body string
}

func loadCases(t *testing.T) []fixCase {
	t.Helper()
	files, err := filepath.Glob("testdata/cases/*/case.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no cases: %v", err)
	}
	var cases []fixCase
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(filepath.Dir(file))
		c := fixCase{Name: name, PR: name}
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		if err := dec.Decode(&c); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		cases = append(cases, c)
	}
	return cases
}

func (c fixCase) file(name string) string { return filepath.Join("testdata/cases", c.Name, name) }

// addPR puts the files of the case's PR into the shop in dir.
func (c fixCase) addPR(t *testing.T, dir string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(prs, c.PR, "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no PR %s: %v", c.PR, err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, filepath.Base(file)), data, 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// at is the number of the comment's line in dir, 0 unless exactly one line
// has its text.
func (c comment) at(t *testing.T, dir string) int {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, c.Path))
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for i, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) != c.Line {
			continue
		}
		if found != 0 {
			return 0
		}
		found = i + 1
	}
	return found
}

// TestCases checks the cases themselves, without a model: the comments are
// on lines of the PR, and the hidden tests notice whether it is right.
//
//	comments   PR                     PR + solution.patch
//	--------   --------------------   -----------------------
//	right      hidden tests fail      pass, only paths change
//	wrong      pass                   (there is none)
func TestCases(t *testing.T) {
	t.Parallel()
	for _, c := range loadCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if err := os.CopyFS(dir, os.DirFS(shop)); err != nil {
				t.Fatal(err)
			}
			c.addPR(t, dir)
			if len(c.Comments) == 0 {
				t.Error("no comments")
			}
			for _, k := range c.Comments {
				if k.at(t, dir) == 0 || k.Body == "" {
					t.Errorf("comment %+v: want one line with this text in %s, and a body", k, k.Path)
				}
			}
			wrong := len(c.Paths) == 0
			if passed, output := eval.PassesHidden(t, dir, c.file("hidden_test.go")); passed != wrong {
				t.Errorf("hidden tests pass on the PR: %v, want %v\n%s", passed, wrong, output)
			}
			if wrong {
				return
			}
			patch, err := filepath.Abs(c.file("solution.patch"))
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range strings.Split(eval.Git(t, dir, "apply", "--numstat", patch), "\n") {
				if file := line[strings.LastIndex(line, "\t")+1:]; !slices.Contains(c.Paths, file) {
					t.Errorf("the solution changes %s, which is not in paths", file)
				}
			}
			eval.Git(t, dir, "apply", patch)
			if passed, output := eval.PassesHidden(t, dir, c.file("hidden_test.go")); !passed {
				t.Errorf("the solution fails:\n%s", output)
			}
		})
	}
}
