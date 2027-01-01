package system

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestFixerAgent: mint run has the fixer of .mint/agents.yaml answer the
// changes Alice requested. Its commits become the next revision and its
// replies go to her comments (R-AGT-07).
//
//	the fixer                     PR                       the run ends with
//	---------------------------   ----------------------   ------------------------
//	commits a fix and replies     revision 2, reviewed     a human has to review
//	only replies                  still revision 1         a human reads the reply
func TestFixerAgent(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-FIX-01")
	for name, c := range map[string]struct {
		work, reply, why string
		revision         int
	}{
		"fixes":    {`echo "package x // x" > x.go && git commit -qam "docs(x): say what x is"`, "Said so.", "a human has to review", 2},
		"declines": {"true", "The name says it.", "see its replies", 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, svc, ids := runFixture(t, false, "feat: add x")
			issue := ids["feat: add x"]
			write(t, dir, "x.go", "package x\n")
			eval.Git(t, dir, "add", "x.go")
			eval.Git(t, dir, "commit", "-qm", "feat: add x")
			pr := must[*api.PR](t)(svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: add x", Description: "Closes " + issue, AgentName: "author"}))
			must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "request-changes",
				Comments: []api.CommentInput{{Path: "x.go", StartLine: 1, Body: "Say what x is."}}}))
			eval.Git(t, dir, "checkout", "-q", "main") // the fixer needs the PR's branch

			claude, bin := writerStandIn(t, c.work, `{"replies":[{"comment":1,"text":"`+c.reply+`"}],"question":""}`)
			got := must[[]api.RunResult](t)(svc.Run(ctx, []string{issue}, svc.ClaudeCode(claude)))[0]
			if got.Outcome != "waiting" || !strings.Contains(got.Why, c.why) {
				t.Fatalf("run: %+v, want it to wait because %q", got, c.why)
			}
			if input, _ := os.ReadFile(filepath.Join(bin, "input.txt")); !strings.Contains(string(input), "1. Alice on x.go, now at lines 1-1: Say what x is.") {
				t.Errorf("the fixer got to read:\n%s", input)
			}
			pr = must[*api.PR](t)(svc.GetPR(ctx, pr.ID))
			replies := pr.Reviews[0].Comments[0].Replies
			if pr.Revision != c.revision || len(replies) != 1 || replies[0].Body != c.reply || replies[0].Author.Email != "fixer@agents.mint.invalid" {
				t.Errorf("PR at revision %d with replies %+v", pr.Revision, replies)
			}
			for _, e := range pr.Timeline {
				if e.Actor.Name == "fixer" && (e.Run == nil || e.Run.Issue != issue) {
					t.Errorf("%s is signed with %+v", e.Type, e.Run)
				}
			}
		})
	}
}
