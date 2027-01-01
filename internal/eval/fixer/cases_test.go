package fixer

import (
	"bytes"
	"context"
	"os"
	"os/exec"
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

// fixCase is a PR with a review to answer or a conflict to resolve, and what
// a good fixer may change for it.
type fixCase struct {
	Name     string    `yaml:"-"` // of its folder
	PR       string    // folder in prs, the case's own name if empty
	Comments []comment // what the review says, none for a conflict
	Main     string    // for a conflict: message of the commit that main.patch makes on main
	Paths    []string  // files that the fixer may change, none if it has to leave all as it is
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

func (c fixCase) file(t *testing.T, name string) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("testdata/cases", c.Name, name))
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// repo sets the case up in a repository and returns the folder that the
// fixer would start from.
//
//	main     shop + .mint/ ── main.patch   ◄── start, for a conflict
//	                 └─────── the PR     ◄── start, for a review (branch change)
func (c fixCase) repo(t *testing.T) string {
	t.Helper()
	dir := eval.Repo(t, "Alice")
	commit := func(msg string) {
		eval.Git(t, dir, "add", "-A")
		eval.Git(t, dir, "commit", "-qm", msg)
	}
	if err := os.CopyFS(dir, os.DirFS(shop)); err != nil {
		t.Fatal(err)
	}
	if _, err := api.Init(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	commit("feat: add the shop")
	eval.Git(t, dir, "checkout", "-qb", "change")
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
	commit("feat: change the shop")
	if c.Main != "" {
		eval.Git(t, dir, "checkout", "-q", "main")
		eval.Git(t, dir, "apply", c.file(t, "main.patch"))
		commit(c.Main)
	}
	return dir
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
// on lines of the PR, conflicts are conflicts, and the hidden tests notice
// whether the fixer's work is right.
//
//	case               hidden tests at the start   with solution.patch
//	----------------   -------------------------   -----------------------
//	right comments     fail                        pass, only paths change
//	wrong comments     pass                        (there is none)
//	conflict           fail                        pass, only paths change
//	conflict to leave  (there are none)            (there is none)
func TestCases(t *testing.T) {
	t.Parallel()
	for _, c := range loadCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			dir := c.repo(t)
			if (len(c.Comments) == 0) != (c.Main != "") {
				t.Error("want either comments or main")
			}
			for _, k := range c.Comments {
				if k.at(t, dir) == 0 || k.Body == "" {
					t.Errorf("comment %+v: want one line with this text in %s, and a body", k, k.Path)
				}
			}
			if c.Main != "" {
				if err := exec.Command("git", "-C", dir, "merge-tree", "--write-tree", "main", "change").Run(); err == nil {
					t.Error("the PR does not conflict with main")
				}
			}
			leave := len(c.Paths) == 0
			if leave && c.Main != "" {
				return
			}
			hidden := c.file(t, "hidden_test.go")
			if passed, output := eval.PassesHidden(t, dir, hidden); passed != leave {
				t.Errorf("hidden tests pass at the start: %v, want %v\n%s", passed, leave, output)
			}
			if leave {
				return
			}
			patch := c.file(t, "solution.patch")
			for _, line := range strings.Split(eval.Git(t, dir, "apply", "--numstat", patch), "\n") {
				if file := line[strings.LastIndex(line, "\t")+1:]; !slices.Contains(c.Paths, file) {
					t.Errorf("the solution changes %s, which is not in paths", file)
				}
			}
			eval.Git(t, dir, "apply", patch)
			if passed, output := eval.PassesHidden(t, dir, hidden); !passed {
				t.Errorf("the solution fails:\n%s", output)
			}
		})
	}
}
