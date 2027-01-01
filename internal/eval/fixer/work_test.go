package fixer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// work is what the fixer left after one run on a case. It says nothing
// about how good that is: see fixCase.score.
type work struct {
	Case     string        // its name
	Answered bool          // every comment has its reply
	Changed  bool          // the PR has a new revision
	Patch    string        // what the fixer changed, for a conflict compared to main
	Agent    *api.AgentRun // nil if the run failed
	CLI      string        // version of Claude Code
}

// onlyFixer ends the run of an issue once the fixer is done.
type onlyFixer struct{ api.Agents }

func (onlyFixer) Review(context.Context, api.AgentTask) (api.ReviewInput, error) {
	return api.ReviewInput{}, errors.New("this eval needs no review")
}

// openPR opens the case's PR in dir as the author agent, and reviews it:
// Alice requests changes, or approves a PR that conflicts with main.
func (c fixCase) openPR(t *testing.T, svc *api.Service, dir string) *api.PR {
	t.Helper()
	ctx := context.Background()
	data, err := os.ReadFile(filepath.Join(prs, c.PR, "case.yaml"))
	check(t, err)
	var about struct {
		Issue struct{ Title, Body string }
		PR    struct{ Title, Description string }
	}
	check(t, yaml.Unmarshal(data, &about))
	issue, err := svc.AddIssue(ctx, api.AddIssueInput{Title: about.Issue.Title, Body: about.Issue.Body})
	check(t, err)
	eval.Git(t, dir, "checkout", "-q", "change")
	pr, err := svc.OpenPR(ctx, api.OpenPRInput{Title: about.PR.Title, Description: about.PR.Description + "\n\nCloses " + issue.ID, AgentName: "author"})
	check(t, err)
	review := api.ReviewInput{PR: pr.ID, Verdict: "approve"}
	for _, k := range c.Comments {
		review.Verdict = "request-changes"
		review.Comments = append(review.Comments, api.CommentInput{Path: k.Path, StartLine: k.at(t, dir), Body: k.Body})
	}
	pr, err = svc.SubmitReview(ctx, review)
	check(t, err)
	eval.Git(t, dir, "checkout", "-q", "main") // the fixer needs the PR's branch
	return pr
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// fix has mint run the fixer on the case, once. It uses nothing of what is
// expected.
//
//	case ──► PR + review ──► mint run ──► claude ──► replies
//	                                         └─────► revision 2 ──► patch
func (c fixCase) fix(t *testing.T, claude string) work {
	t.Helper()
	ctx := context.Background()
	dir := c.repo(t)
	svc, err := api.Open(ctx, dir)
	check(t, err)
	pr := c.openPR(t, svc, dir)
	from := pr.Revisions[0].Head
	if c.Main != "" {
		from = "main"
	}
	results, err := svc.Run(ctx, []string{pr.Issues[0]}, onlyFixer{svc.ClaudeCodeReading(claude, eval.Reads(t))})
	check(t, err)
	pr, err = svc.GetPR(ctx, pr.ID)
	check(t, err)

	w := work{Case: c.Name, Changed: pr.Revision > 1}
	if w.Agent, w.CLI = readLog(t, dir); w.Agent == nil {
		t.Logf("%s: the fixer failed: %s", c.Name, results[0].Why)
		return w
	}
	w.Answered = !slices.ContainsFunc(pr.Reviews[0].Comments, func(k api.ReviewComment) bool { return len(k.Replies) == 0 })
	if w.Changed {
		w.Patch = eval.Patch(t, dir, from+".."+pr.Revisions[len(pr.Revisions)-1].Head)
	}
	return w
}

// readLog reads which agent ran from the log of the only run in dir, nil if
// it failed.
func readLog(t *testing.T, dir string) (*api.AgentRun, string) {
	t.Helper()
	logs, err := filepath.Glob(filepath.Join(dir, ".git", "mint", "runs", "*.json"))
	if err != nil || len(logs) != 1 {
		t.Fatalf("%d logs of runs, want 1: %v", len(logs), err)
	}
	var log struct {
		api.AgentRun
		CLI, Error string
	}
	eval.ReadJSON(t, logs[0], &log)
	if log.Error != "" {
		return nil, log.CLI
	}
	return &log.AgentRun, log.CLI
}
