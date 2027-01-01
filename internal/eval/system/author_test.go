package system

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// writerStandIn is a stand-in for Claude Code as an author or fixer: it
// keeps what it gets to read in input.txt, runs work in its folder and gives
// the answer. As a reviewer it finds nothing.
func writerStandIn(t *testing.T, work, answer string) (command, bin string) {
	t.Helper()
	bin = t.TempDir()
	write(t, bin, "answer.json", `{"type":"result","is_error":false,"structured_output":`+answer+`}`)
	write(t, bin, "reviewer.json", answered(""))
	write(t, bin, "claude", "#!/bin/sh\n"+
		`if [ "$1" = --version ]; then echo 9.9.9; exit; fi`+"\n"+
		`case "$*" in *"You review"*) cat `+bin+"/reviewer.json; exit;; esac\n"+
		"cat > "+bin+"/input.txt\n"+work+"\ncat "+bin+"/answer.json\n")
	command = filepath.Join(bin, "claude")
	if err := os.Chmod(command, 0o755); err != nil {
		t.Fatal(err)
	}
	return command, bin
}

// TestAuthorAgent: mint run has the author of .mint/agents.yaml solve an
// issue, and opens the PR from its commits and its answer (R-AGT-03,
// R-AGT-05).
//
//	issue ──► claude, in a copy of main ──► commits + answer ──► PR ──► review
func TestAuthorAgent(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-AUT-01")
	dir, svc, ids := runFixture(t, false, "Discounts")
	issue := ids["Discounts"]
	claude, bin := writerStandIn(t, `echo "5 %" > discount.txt && git add . && git commit -qm "feat(shop): add discounts"`,
		`{"title":"feat(shop): add discounts","what":"Adds them.","why":"The issue asks.","tested":"By hand.","question":"","adr":""}`)
	got := must[[]api.RunResult](t)(svc.Run(ctx, []string{issue}, svc.ClaudeCode(claude)))[0]
	if got.Outcome != "waiting" || !strings.Contains(got.Why, "a human has to review") {
		t.Fatalf("run: %+v, want a PR that waits for a human", got)
	}
	if input, _ := os.ReadFile(filepath.Join(bin, "input.txt")); !strings.HasPrefix(string(input), "# Issue: Discounts\n") {
		t.Errorf("the author got to read:\n%s", input)
	}
	pr := must[*api.PR](t)(svc.GetPR(ctx, got.PR))
	if pr.Title != "feat(shop): add discounts" || pr.TargetBranch != "main" || pr.Author.Email != "author@agents.mint.invalid" ||
		!strings.HasPrefix(pr.Description, "## What changed\n\nAdds them.") || !strings.HasSuffix(pr.Description, "Closes "+issue) {
		t.Errorf("PR: %+v", pr)
	}
	if run := pr.Timeline[0].Run; run == nil || run.Version != "1" || run.Issue != issue || run.StartedBy.Name != "Alice" {
		t.Errorf("the PR is signed with %+v", run)
	}
	if file := eval.Git(t, dir, "show", pr.SourceBranch+":discount.txt"); file != "5 %" {
		t.Errorf("the PR's branch has %q", file)
	}
}

// TestAuthorAsks: a question of the author becomes a comment on the issue,
// which waits until a person answers. The author then reads the answer.
//
//	run ──► question ──► waiting ──► run ──► still waiting
//	                        └── Alice answers ──► run ──► author reads it
func TestAuthorAsks(t *testing.T) {
	t.Parallel()
	eval.Backends(t, "E-FAC-02")
	_, svc, ids := runFixture(t, false, "Discounts")
	issue := ids["Discounts"]
	claude, bin := writerStandIn(t, "echo run >> $(dirname $0)/runs.txt",
		`{"title":"","what":"","why":"","tested":"","question":"Per item or per cart?","adr":""}`)
	run := func() api.RunResult {
		return must[[]api.RunResult](t)(svc.Run(ctx, []string{issue}, svc.ClaudeCode(claude)))[0]
	}
	for range 2 {
		if got := run(); got.Outcome != "waiting" || got.PR != "" || got.Why != "author asks: Per item or per cart?" {
			t.Errorf("run: %+v, want it to wait for an answer", got)
		}
	}
	is := must[*api.Issue](t)(svc.GetIssue(ctx, issue))
	if len(is.Comments) != 1 || is.Comments[0].Author.Kind != "agent" {
		t.Errorf("comments: %+v, want one question", is.Comments)
	}
	must[*api.Issue](t)(svc.CommentIssue(ctx, issue, "Per cart.", ""))
	run()
	if runs, _ := os.ReadFile(filepath.Join(bin, "runs.txt")); strings.Count(string(runs), "run") != 2 {
		t.Errorf("the author ran %q, want once per question and once per answer", runs)
	}
	if input, _ := os.ReadFile(filepath.Join(bin, "input.txt")); !strings.Contains(string(input), "author: Per item or per cart?\n\nAlice: Per cart.\n") {
		t.Errorf("the author got to read:\n%s", input)
	}
}
