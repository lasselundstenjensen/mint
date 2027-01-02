package system

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rs/zerolog"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// reviewedRun lets mint run review the PR of an issue with a stand-in for
// Claude Code that prints out, and returns the result and what mint gave
// the agent to read.
//
//	issue ◄── PR by the author agent, adds x.go ──► mint run ──► claude (stand-in)
func reviewedRun(t *testing.T, dir string, svc *api.Service, issue, out string) (api.RunResult, string) {
	t.Helper()
	write(t, dir, "x.go", "package x\n")
	eval.Git(t, dir, "add", "x.go")
	eval.Git(t, dir, "commit", "-qm", "feat: add x")
	must[*api.PR](t)(svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: add x", Description: "Closes " + issue, AgentName: "author"}))
	bin := t.TempDir()
	write(t, bin, "out.json", out)
	write(t, bin, "claude", "#!/bin/sh\n"+
		`if [ "$1" = --version ]; then echo 9.9.9; exit; fi`+"\n"+
		"cat > "+bin+"/input.txt; ls -a > "+bin+"/files.txt; cat "+bin+"/out.json\n")
	if err := os.Chmod(filepath.Join(bin, "claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	logged := zerolog.New(&log).WithContext(ctx)
	results := must[[]api.RunResult](t)(svc.Run(logged, []string{issue}, svc.ClaudeCode(filepath.Join(bin, "claude"))))
	input, _ := os.ReadFile(filepath.Join(bin, "input.txt"))
	if files, _ := os.ReadFile(filepath.Join(bin, "files.txt")); !strings.Contains(string(files), "x.go") {
		t.Errorf("the agent did not work in a copy of the PR's code: %s", files)
	}
	if !strings.Contains(log.String(), `"message":"agent started"`) || !strings.Contains(log.String(), `"message":"agent ended"`) {
		t.Errorf("mint's log does not show the agent's run:\n%s", log.String())
	}
	if failed := strings.Contains(log.String(), `"message":"factory step failed"`); failed != (results[0].Outcome == api.OutcomeFailed) {
		t.Errorf("outcome %s, but the log has a failed step: %v", results[0].Outcome, failed)
	}
	return results[0], string(input)
}

// answered is what Claude Code prints for an answer of the reviewer.
func answered(findings string) string {
	return `{"type":"result","is_error":false,"structured_output":{"summary":"Adds x.","confidence":0.9,"question":"","findings":[` + findings + `]}}`
}

// TestReviewerAgent: mint run has the reviewer of .mint/agents.yaml review
// a PR. The review is signed with the run that made it, and the run's log
// holds all that went in and came out (R-AGT-03, R-AGT-11).
//
//	.mint/ on main + issue + PR ──► claude ──► answer ──► review on the PR
//	                                                └──► .git/mint/runs/<run>.json
func TestReviewerAgent(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-AGT-07")
	dir, svc, ids := runFixture(t, false, "feat: add x")
	issue := ids["feat: add x"]
	// The PR's own version of the reviewer must not count.
	write(t, dir, ".mint/agents.yaml", "agents: []\n")
	eval.Git(t, dir, "commit", "-qam", "chore: no reviewer please")
	eval.Git(t, dir, "checkout", "-q", "main")
	write(t, dir, ".mint/policy.yaml", "critical_areas: []\n")
	eval.Git(t, dir, "commit", "-qam", "chore: no critical areas")
	eval.Git(t, dir, "checkout", "-q", "feat/x")

	finding := `{"path":"x.go","start_line":1,"end_line":1,"severity":"minor","text":"Say what x is."}`
	used := `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"x.go"}}]}}` + "\n"
	got, input := reviewedRun(t, dir, svc, issue, used+answered(finding))
	if got.Outcome != "waiting" || !strings.Contains(got.Why, "a human has to review") {
		t.Errorf("run: %+v, want the approval to wait for a human", got)
	}
	if !strings.Contains(input, "# Issue: feat: add x") || !strings.Contains(input, "1 + package x") {
		t.Errorf("the reviewer got to read:\n%s", input)
	}
	pr := must[*api.PR](t)(svc.GetPR(ctx, got.PR))
	if len(pr.Reviews) != 1 {
		t.Fatalf("%d reviews, want 1", len(pr.Reviews))
	}
	review := pr.Reviews[0]
	if review.Verdict != "approve" || review.Reviewer.Email != "reviewer@agents.mint.invalid" || len(review.Comments) != 1 || review.Comments[0].Body != "minor: Say what x is." {
		t.Errorf("review: %+v", review)
	}
	run := pr.Timeline[len(pr.Timeline)-1].Run
	if run == nil || run.Version != "1" || run.Model != "claude-opus-5-6" || len(run.Config) != 64 || run.Issue != issue || run.StartedBy.Name != "Alice" {
		t.Fatalf("signed with %+v", run)
	}

	data, err := os.ReadFile(filepath.Join(dir, ".git", "mint", "runs", run.ID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var log struct {
		Agent                      struct{ Name, Model string }
		Prompt, Input, Output, CLI string
		PR                         string
	}
	if err := json.Unmarshal(data, &log); err != nil {
		t.Fatal(err)
	}
	if log.Agent.Name != "reviewer" || log.Agent.Model != run.Model || !strings.HasPrefix(log.Prompt, "You review") || log.Input != input ||
		!strings.HasPrefix(log.Output, used) || !strings.Contains(log.Output, "Say what x is.") || log.CLI != "9.9.9" || log.PR != pr.ID {
		t.Errorf("log: %s", data)
	}
}

// TestReviewerAgentFails: a review that cannot be used leaves the PR as it
// was, and the run says why and where its log is.
func TestReviewerAgentFails(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-AGT-06")
	for name, c := range map[string]struct{ out, why string }{
		"agent fails":           {`{"type":"result","is_error":true,"result":"Not logged in"}`, "Not logged in"},
		"line outside the diff": {answered(`{"path":"x.go","start_line":7,"end_line":7,"severity":"minor","text":"Hm."}`), "x.go"},
		"secret in a finding":   {answered(`{"path":"x.go","start_line":1,"end_line":1,"severity":"minor","text":"Drop AKIA` + strings.Repeat("A", 16) + `."}`), "the agent's answer holds an AWS access key"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, svc, ids := runFixture(t, false, "feat: add x")
			got, _ := reviewedRun(t, dir, svc, ids["feat: add x"], c.out)
			if got.Outcome != "failed" || !strings.Contains(got.Why, c.why) || !strings.Contains(got.Why, "log: .git/mint/runs/") {
				t.Errorf("run: %+v, want it to fail with %q and name the log", got, c.why)
			}
			if pr := must[*api.PR](t)(svc.GetPR(ctx, got.PR)); len(pr.Reviews) != 0 {
				t.Errorf("reviews: %+v", pr.Reviews)
			}
		})
	}
}
