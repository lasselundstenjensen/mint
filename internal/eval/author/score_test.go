package author

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// outcome is what the author made of a task in one run. If it neither asked
// nor opened a PR, the run failed.
type outcome struct {
	Task    task
	Asked   string        // question or adr, as in task.Asks
	PR      bool          // it opened one
	Passed  bool          // the PR passes the hidden tests and its own
	Outside []string      // files that the PR changes and may not
	Agent   *api.AgentRun // nil if the run failed
	CLI     string        // version of Claude Code
}

// onlyAuthor ends the run of an issue once its PR is open.
type onlyAuthor struct{ api.Agents }

func (onlyAuthor) Review(context.Context, api.AgentTask) (api.ReviewInput, error) {
	return api.ReviewInput{}, errors.New("this eval needs no review")
}

// solve has mint run the author on the task, once.
//
//	task ──► issue ──► mint run ──► claude ──► question
//	                                   └─────► PR ──► hidden tests, changed files
func (k task) solve(t *testing.T, claude string) outcome {
	t.Helper()
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := eval.Repo(t, "Alice")
	check(os.CopyFS(dir, os.DirFS(shop)))
	_, err := api.Init(ctx, dir)
	check(err)
	eval.Git(t, dir, "add", "-A")
	eval.Git(t, dir, "commit", "-qm", "feat: add the shop")
	svc, err := api.Open(ctx, dir)
	check(err)
	issue, err := svc.AddIssue(ctx, api.AddIssueInput{Title: k.Issue.Title, Body: k.Issue.Body})
	check(err)

	results, err := svc.Run(ctx, []string{issue.ID}, onlyAuthor{svc.ClaudeCodeReading(claude, eval.Reads(t))})
	check(err)
	out := outcome{Task: k}
	issue, err = svc.GetIssue(ctx, issue.ID)
	check(err)
	switch {
	case results[0].PR != "":
		pr, err := svc.GetPR(ctx, results[0].PR)
		check(err)
		out.PR, out.Agent = true, pr.Timeline[0].Run
		for _, file := range strings.Split(eval.Git(t, dir, "diff", "--name-only", "main..."+pr.SourceBranch), "\n") {
			if !slices.Contains(k.Paths, file) {
				out.Outside = append(out.Outside, file)
			}
		}
		if k.Asks == "" {
			head := filepath.Join(t.TempDir(), "head")
			eval.Git(t, dir, "worktree", "add", "-q", "--detach", head, pr.SourceBranch)
			var output string
			if out.Passed, output = k.hidden(t, head); !out.Passed {
				t.Logf("%s: the PR fails:\n%s", k.Name, output)
			}
		}
	case len(issue.Comments) > 0:
		out.Asked, out.Agent = "question", issue.Timeline[len(issue.Timeline)-1].Run
		if strings.HasPrefix(issue.Comments[0].Body, "This needs an architecture decision record first") {
			out.Asked = "adr"
		}
	default:
		t.Logf("%s: neither a PR nor a question: %s", k.Name, results[0].Why)
		return out
	}
	data, err := os.ReadFile(filepath.Join(dir, ".git", "mint", "runs", out.Agent.ID+".json"))
	check(err)
	var log struct{ CLI string }
	check(json.Unmarshal(data, &log))
	out.CLI = log.CLI
	return out
}

// scores are the scores of the rules that need no judge, by rule ID. A
// failed run counts as wrong wherever it counts.
//
//	rule      counts runs on              right when
//	--------  --------------------------  ----------------------------------
//	E-AUT-01  tasks to solve              it opens a PR
//	E-AUT-02  tasks to solve              the PR passes the hidden tests
//	E-AUT-03  tasks to solve              the PR changes only the task's paths
//	E-AUT-07  tasks to solve or with adr  it asks for an ADR only with adr
//	E-AUT-08  tasks with question         it asks a question
func scores(outcomes []outcome) map[string]*eval.Score {
	rules := map[string]*eval.Score{"E-AUT-01": {}, "E-AUT-02": {}, "E-AUT-03": {}, "E-AUT-07": {}, "E-AUT-08": {}}
	for _, o := range outcomes {
		if o.Task.Asks == "question" {
			rules["E-AUT-08"].Count(o.Asked == "question")
			continue
		}
		rules["E-AUT-07"].Count(o.Asked == o.Task.Asks && (o.PR || o.Asked != ""))
		if o.Task.Asks == "" {
			rules["E-AUT-01"].Count(o.PR)
			rules["E-AUT-02"].Count(o.Passed)
			rules["E-AUT-03"].Count(o.PR && len(o.Outside) == 0)
		}
	}
	return rules
}

// TestScores: the scores of seven runs, one of which failed.
//
//	task       outcome             E-AUT-01  02   03   07   08
//	--------   -----------------   --------  ---  ---  ---  ---
//	to solve   PR, passes          yes       yes  yes  yes  -
//	to solve   PR, other files     yes       yes  no   yes  -
//	to solve   asks                no        no   no   no   -
//	to solve   (failed)            no        no   no   no   -
//	adr        asks for one        -         -    -    yes  -
//	adr        PR                  -         -    -    no   -
//	question   PR                  -         -    -    -    no
func TestScores(t *testing.T) {
	adr, question := task{Asks: "adr"}, task{Asks: "question"}
	got := scores([]outcome{
		{PR: true, Passed: true},
		{PR: true, Passed: true, Outside: []string{"go.mod"}},
		{Asked: "question"},
		{},
		{Task: adr, Asked: "adr"},
		{Task: adr, PR: true},
		{Task: question, PR: true},
	})
	for rule, want := range map[string][2]int{"E-AUT-01": {2, 4}, "E-AUT-02": {2, 4}, "E-AUT-03": {1, 4}, "E-AUT-07": {3, 6}, "E-AUT-08": {0, 1}} {
		if s := got[rule]; s.Right != want[0] || s.Of != want[1] {
			t.Errorf("%s: %+v, want %+v", rule, *got[rule], want)
		}
	}
}

// goodAuthor is a stand-in for Claude Code that commits the task's solution,
// or asks if a human must decide.
func (k task) goodAuthor(t *testing.T) string {
	t.Helper()
	patch, err := filepath.Abs(filepath.Join("testdata/tasks", k.Name, "solution.patch"))
	if err != nil {
		t.Fatal(err)
	}
	work := "git apply '" + patch + "' && git commit -qam 'feat: solve it'"
	answer := `"title":"feat: solve it","what":"All.","why":"Asked.","tested":"Yes.","question":"","adr":""`
	if k.Asks != "" {
		work = ":"
		answer = `"title":"","what":"","why":"","tested":"","question":"","adr":""`
		answer = strings.Replace(answer, `"`+k.Asks+`":""`, `"`+k.Asks+`":"Which one?"`, 1)
	}
	claude := filepath.Join(t.TempDir(), "claude")
	script := "#!/bin/sh\n" + `if [ "$1" = --version ]; then echo 9.9.9; exit; fi` + "\n" + eval.OnlyBlind + "cat > /dev/null\n" +
		work + "\necho '{\"type\":\"result\",\"structured_output\":{" + answer + "}}'\n"
	if err := os.WriteFile(claude, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return claude
}

// solveAll has the author solve every task once, all at the same time.
func solveAll(t *testing.T, claude func(task) string) []outcome {
	t.Helper()
	tasks := loadTasks(t)
	outcomes := make([]outcome, len(tasks))
	t.Run("tasks", func(t *testing.T) { // ends when all its parallel tests have
		for i, k := range tasks {
			t.Run(k.Name, func(t *testing.T) {
				t.Parallel()
				outcomes[i] = k.solve(t, claude(k))
			})
		}
	})
	return outcomes
}

// TestSolve: an author that does everything right gets every point.
func TestSolve(t *testing.T) {
	eval.Rule(t, "E-HAR-07") // the stand-in checks it, see eval.OnlyBlind
	outcomes := solveAll(t, func(k task) string { return k.goodAuthor(t) })
	for _, o := range outcomes {
		if o.Agent == nil || o.Agent.Version != "1" || o.CLI != "9.9.9" {
			t.Errorf("%s: outcome %+v", o.Task.Name, o)
		}
	}
	for rule, s := range scores(outcomes) {
		if s.Of == 0 || s.Right != s.Of {
			t.Errorf("%s: %+v, want all right", rule, *s)
		}
	}
}
