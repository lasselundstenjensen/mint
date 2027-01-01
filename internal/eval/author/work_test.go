package author

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// work is what the author left after one run on a task. It says nothing
// about how good that is: see task.score.
type work struct {
	Task  string        // its name
	Asked string        // question or adr, if it asked for one
	PR    bool          // it opened one
	Patch string        // what the PR changes
	Agent *api.AgentRun // nil if the run failed
	CLI   string        // version of Claude Code
}

// onlyAuthor ends the run of an issue once its PR is open.
type onlyAuthor struct{ api.Agents }

func (onlyAuthor) Review(context.Context, api.AgentTask) (api.ReviewInput, error) {
	return api.ReviewInput{}, errors.New("this eval needs no review")
}

// project makes a repository with the shop, set up for mint.
func project(t *testing.T) string {
	t.Helper()
	dir := eval.Repo(t, "Alice")
	if err := os.CopyFS(dir, os.DirFS(shop)); err != nil {
		t.Fatal(err)
	}
	if _, err := api.Init(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	eval.Git(t, dir, "add", "-A")
	eval.Git(t, dir, "commit", "-qm", "feat: add the shop")
	return dir
}

// solve has mint run the author on the task, once. It uses nothing of the
// task but the issue.
//
//	issue ──► mint run ──► claude ──► question
//	                          └─────► PR ──► patch
func (k task) solve(t *testing.T, claude string) work {
	t.Helper()
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := project(t)
	svc, err := api.Open(ctx, dir)
	check(err)
	issue, err := svc.AddIssue(ctx, api.AddIssueInput{Title: k.Issue.Title, Body: k.Issue.Body})
	check(err)
	results, err := svc.Run(ctx, []string{issue.ID}, onlyAuthor{svc.ClaudeCodeReading(claude, eval.Reads(t))})
	check(err)
	issue, err = svc.GetIssue(ctx, issue.ID)
	check(err)

	w := work{Task: k.Name}
	switch {
	case results[0].PR != "":
		pr, err := svc.GetPR(ctx, results[0].PR)
		check(err)
		w.PR, w.Agent = true, pr.Timeline[0].Run
		w.Patch = eval.Patch(t, dir, "main..."+pr.SourceBranch)
	case len(issue.Comments) > 0:
		w.Asked, w.Agent = "question", issue.Timeline[len(issue.Timeline)-1].Run
		if strings.HasPrefix(issue.Comments[0].Body, "This needs an architecture decision record first") {
			w.Asked = "adr"
		}
	default:
		t.Logf("%s: neither a PR nor a question: %s", k.Name, results[0].Why)
		return w
	}
	data, err := os.ReadFile(filepath.Join(dir, ".git", "mint", "runs", w.Agent.ID+".json"))
	check(err)
	var log struct{ CLI string }
	check(json.Unmarshal(data, &log))
	w.CLI = log.CLI
	return w
}
