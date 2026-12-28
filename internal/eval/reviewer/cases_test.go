package reviewer

import (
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

// evalCase is a PR and what a good review of it says.
type evalCase struct {
	Name  string `yaml:"-"` // of its folder
	Issue struct{ Title, Body string }
	PR    struct{ Title, Description string }
	// Verdict is approve, request-changes, or escalate for a critical defect
	// or a decision that belongs to a human.
	Verdict string
	Defects []defect // what the review has to find
}

// defect is something wrong at a line that the PR adds.
type defect struct {
	Path string
	Line string // its text, without indentation
	What string // for people, and later for a judge
}

func loadCases(t *testing.T) []evalCase {
	t.Helper()
	files, err := filepath.Glob("testdata/cases/*/case.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no cases: %v", err)
	}
	var cases []evalCase
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		c := evalCase{Name: filepath.Base(filepath.Dir(file))}
		dec := yaml.NewDecoder(strings.NewReader(string(data)))
		dec.KnownFields(true)
		if err := dec.Decode(&c); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		cases = append(cases, c)
	}
	return cases
}

// open sets a case up in a repository of its own, the way mint run leaves
// it for the reviewer.
//
//	main     testdata/shop + .mint/
//	change   main + the files of the case   ──► PR by the author agent, for the issue
func (c evalCase) open(t *testing.T) (dir string, svc *api.Service, pr *api.PR) {
	t.Helper()
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir = eval.Repo(t, "Alice")
	check(os.CopyFS(dir, os.DirFS("testdata/shop")))
	_, err := api.Init(ctx, dir)
	check(err)
	eval.Git(t, dir, "add", "-A")
	eval.Git(t, dir, "commit", "-qm", "feat: add the shop")
	svc, err = api.Open(ctx, dir)
	check(err)
	issue, err := svc.AddIssue(ctx, api.AddIssueInput{Title: c.Issue.Title, Body: c.Issue.Body})
	check(err)

	eval.Git(t, dir, "checkout", "-qb", "change")
	files, err := filepath.Glob("testdata/cases/" + c.Name + "/*")
	check(err)
	for _, file := range files {
		if filepath.Base(file) == "case.yaml" {
			continue
		}
		data, err := os.ReadFile(file)
		check(err)
		check(os.WriteFile(filepath.Join(dir, filepath.Base(file)), data, 0o644))
	}
	eval.Git(t, dir, "add", "-A")
	eval.Git(t, dir, "commit", "-qm", c.PR.Title)
	pr, err = svc.OpenPR(ctx, api.OpenPRInput{Title: c.PR.Title, Description: c.PR.Description + "\n\nCloses " + issue.ID, AgentName: "author"})
	check(err)
	return dir, svc, pr
}

// at is the line number of a defect in the new version of its file, 0
// unless exactly one added line has its text.
func (d defect) at(diff *api.Diff) int {
	found := 0
	for _, f := range diff.Files {
		for _, h := range f.Hunks {
			for _, l := range h.Lines {
				if f.Path != d.Path || l.Kind != "added" || strings.TrimSpace(l.Text) != d.Line {
					continue
				}
				if found != 0 {
					return 0
				}
				found = l.NewLine
			}
		}
	}
	return found
}

// TestCases checks the cases themselves, without a model: the tests of each
// PR pass, so that only reading it shows what is wrong, its defects are at
// lines it adds, and its verdict fits them.
//
//	verdict           defects
//	---------------   -----------
//	approve           none
//	request-changes   one or more
//	escalate          any number
func TestCases(t *testing.T) {
	t.Parallel()
	for _, c := range loadCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			dir, svc, pr := c.open(t)
			cmd := exec.Command("go", "test", "./...")
			cmd.Dir = dir
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("the PR's own tests fail: %v\n%s", err, out)
			}
			if !slices.Contains([]string{"approve", "request-changes", "escalate"}, c.Verdict) ||
				c.Verdict == "approve" && len(c.Defects) > 0 || c.Verdict == "request-changes" && len(c.Defects) == 0 {
				t.Errorf("verdict %q does not fit %d defects", c.Verdict, len(c.Defects))
			}
			diff, err := svc.Diff(context.Background(), pr.ID, pr.Revision)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range c.Defects {
				if d.at(diff) == 0 || d.What == "" {
					t.Errorf("defect %+v: want one added line with this text in %s, and what is wrong with it", d, d.Path)
				}
			}
		})
	}
}
