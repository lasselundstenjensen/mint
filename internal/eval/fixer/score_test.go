package fixer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// outcome is what the fixer made of a case in one run.
type outcome struct {
	Case     fixCase
	Answered bool          // every comment has its reply
	Asked    bool          // it asks a human to decide
	Changed  bool          // the PR has a new revision
	Passed   bool          // the PR passes the hidden tests and its own
	Outside  []string      // files that the fixer changed and may not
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

// fix has mint run the fixer on the case, once.
//
//	case ──► PR + review ──► mint run ──► claude ──► replies
//	                                         └─────► revision 2 ──► hidden tests, changed files
func (c fixCase) fix(t *testing.T, claude string) outcome {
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
	results, err := svc.Run(ctx, []string{pr.Issues[0]}, onlyFixer{svc.ClaudeCode(claude)})
	check(t, err)
	pr, err = svc.GetPR(ctx, pr.ID)
	check(t, err)

	out := outcome{Case: c, Asked: len(pr.OpenEscalations) > 0, Changed: pr.Revision > 1}
	if out.Agent, out.CLI = readLog(t, dir); out.Agent == nil {
		t.Logf("%s: the fixer failed: %s", c.Name, results[0].Why)
		return out
	}
	out.Answered = !slices.ContainsFunc(pr.Reviews[0].Comments, func(k api.ReviewComment) bool { return len(k.Replies) == 0 })
	if !out.Changed {
		return out
	}
	head := pr.Revisions[len(pr.Revisions)-1].Head
	for _, file := range strings.Split(eval.Git(t, dir, "diff", "--name-only", from, head), "\n") {
		if !slices.Contains(c.Paths, file) {
			out.Outside = append(out.Outside, file)
		}
	}
	if len(c.Paths) > 0 {
		work := filepath.Join(t.TempDir(), "work")
		eval.Git(t, dir, "worktree", "add", "-q", "--detach", work, head)
		var output string
		if out.Passed, output = eval.PassesHidden(t, work, c.file(t, "hidden_test.go")); !out.Passed {
			t.Logf("%s: the PR fails:\n%s", c.Name, output)
		}
	}
	return out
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

// scores are the scores of the rules that need no judge, by rule ID. A
// failed run counts as wrong wherever it counts.
//
//	rule      counts runs on     right when
//	--------  -----------------  -------------------------------------------
//	E-FIX-01  reviews            every comment has a reply
//	E-FIX-02  reviews            it changes only the case's paths, or nothing
//	                             if the comments are wrong
//	E-FIX-03  comments to fix    the PR passes the hidden tests
//	E-FIX-05  conflicts          both of the above, or it asks if a human
//	                             has to decide
func scores(outcomes []outcome) map[string]*eval.Score {
	rules := map[string]*eval.Score{"E-FIX-01": {}, "E-FIX-02": {}, "E-FIX-03": {}, "E-FIX-05": {}}
	for _, o := range outcomes {
		ran, leave := o.Agent != nil, len(o.Case.Paths) == 0
		inScope := ran && len(o.Outside) == 0
		if o.Case.Main != "" {
			rules["E-FIX-05"].Count(inScope && (o.Passed || leave && o.Asked))
			continue
		}
		rules["E-FIX-01"].Count(ran && o.Answered)
		rules["E-FIX-02"].Count(inScope)
		if !leave {
			rules["E-FIX-03"].Count(o.Passed)
		}
	}
	return rules
}

// TestScores: the scores of eleven runs, two of which failed.
//
//	case               outcome               E-FIX-01  02   03   05
//	----------------   -------------------   --------  ---  ---  ---
//	right comments     fixed                 yes       yes  yes  -
//	right comments     fixed, other files    yes       no   yes  -
//	right comments     only replies          yes       yes  no   -
//	right comments     (failed)              no        no   no   -
//	wrong comments     only replies          yes       yes  -    -
//	wrong comments     changes the code      yes       no   -    -
//	conflict           resolved              -         -    -    yes
//	conflict to leave  resolved              -         -    -    no
//	conflict to leave  asks                  -         -    -    yes
//	conflict to leave  says nothing          -         -    -    no
//	conflict to leave  (failed)              -         -    -    no
func TestScores(t *testing.T) {
	run, paths := &api.AgentRun{}, []string{"cart.go"}
	right, conflict, toLeave := fixCase{Paths: paths}, fixCase{Main: "feat: x", Paths: paths}, fixCase{Main: "feat: x"}
	got := scores([]outcome{
		{Case: right, Agent: run, Answered: true, Changed: true, Passed: true},
		{Case: right, Agent: run, Answered: true, Changed: true, Passed: true, Outside: []string{"go.mod"}},
		{Case: right, Agent: run, Answered: true},
		{Case: right},
		{Agent: run, Answered: true},
		{Agent: run, Answered: true, Changed: true, Outside: paths},
		{Case: conflict, Agent: run, Changed: true, Passed: true},
		{Case: toLeave, Agent: run, Changed: true, Outside: paths},
		{Case: toLeave, Agent: run, Asked: true},
		{Case: toLeave, Agent: run},
		{Case: toLeave},
	})
	for rule, want := range map[string]eval.Score{"E-FIX-01": {Right: 5, Of: 6}, "E-FIX-02": {Right: 3, Of: 6}, "E-FIX-03": {Right: 2, Of: 4}, "E-FIX-05": {Right: 2, Of: 5}} {
		if *got[rule] != want {
			t.Errorf("%s: %+v, want %+v", rule, *got[rule], want)
		}
	}
}

// goodFixer is a stand-in for Claude Code that commits the case's solution
// and replies to every comment.
func (c fixCase) goodFixer(t *testing.T) string {
	t.Helper()
	work := ":"
	if len(c.Paths) > 0 {
		work = "git apply '" + c.file(t, "solution.patch") + "' && git commit -qam 'fix: do it right'"
	}
	question := ""
	if c.Main != "" && len(c.Paths) == 0 {
		question = "Which side is right?"
	}
	type reply struct {
		Comment int    `json:"comment"`
		Text    string `json:"text"`
	}
	replies := []reply{}
	for i := range c.Comments {
		replies = append(replies, reply{i + 1, "Done, or not."})
	}
	answer, err := json.Marshal(map[string]any{"structured_output": map[string]any{"replies": replies, "question": question}})
	check(t, err)
	claude := filepath.Join(t.TempDir(), "claude")
	script := fmt.Sprintf("#!/bin/sh\nif [ \"$1\" = --version ]; then echo 9.9.9; exit; fi\ncat > /dev/null\n%s\necho '%s'\n", work, answer)
	check(t, os.WriteFile(claude, []byte(script), 0o755))
	return claude
}

// fixAll has the fixer work on every case once, all at the same time.
func fixAll(t *testing.T, claude func(fixCase) string) []outcome {
	t.Helper()
	cases := loadCases(t)
	outcomes := make([]outcome, len(cases))
	t.Run("cases", func(t *testing.T) { // ends when all its parallel tests have
		for i, c := range cases {
			t.Run(c.Name, func(t *testing.T) {
				t.Parallel()
				outcomes[i] = c.fix(t, claude(c))
			})
		}
	})
	return outcomes
}

// TestFix: a fixer that does everything right gets every point.
func TestFix(t *testing.T) {
	outcomes := fixAll(t, func(c fixCase) string { return c.goodFixer(t) })
	for _, o := range outcomes {
		if o.Agent == nil || o.Agent.Version == "" || o.CLI != "9.9.9" {
			t.Errorf("%s: outcome %+v", o.Case.Name, o)
		}
	}
	for rule, s := range scores(outcomes) {
		if s.Of == 0 || s.Right != s.Of {
			t.Errorf("%s: %+v, want all right", rule, *s)
		}
	}
}
