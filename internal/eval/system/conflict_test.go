package system

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestFixerConflict: an approved PR of an agent that no longer applies to
// main goes to the fixer. What it makes of the PR's commits, on top of main,
// is the next revision, to review again. main does not move (R-MRG-08).
//
//	base ── main: "main"           approved PR: base ── "one" ── "two"
//
//	the fixer                      PR
//	----------------------------   -----------------------------------
//	adds both commits to main      revision 2 on main, reviewed
//	stops after the first          still revision 1, waits for a human
//	leaves it                      still revision 1, waits for a human
//	asks what a human decides      still revision 1, escalated; reads the answer next time
//	commits conflict markers       still revision 1, waits for a human
func TestFixerConflict(t *testing.T) {
	t.Parallel()
	// The second commit applies by itself once the first is resolved.
	const resolve = `git cherry-pick PR >&2; printf 'main\none\n' > a.txt; git add a.txt; git -c core.editor=true cherry-pick --continue >&2`
	for name, c := range map[string]struct {
		work, question, why string
		revision            int
	}{
		"resolves": {resolve, "", "a human has to review", 2},
		"stops":    {strings.Replace(resolve, "PR", "PR~1", 1), "", "moved 1 of the PR's 2 commits", 1},
		"markers":  {"git cherry-pick PR >&2; for commit in 1 2; do git add a.txt; git -c core.editor=true cherry-pick --continue >&2; done; true", "", "left conflict markers in a.txt", 1},
		"asks":     {"true", "Is it one or main?", "a human has to review", 1},
		"leaves":   {"true", "", "moved 0 of the PR's 2 commits", 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for range eval.Backends(t, "E-MRG-07") {
				dir, svc, ids := runFixture(t, false, "feat: add a")
				issue := ids["feat: add a"]
				commit := func(text, msg string) {
					write(t, dir, "a.txt", text)
					eval.Git(t, dir, "add", "a.txt")
					eval.Git(t, dir, "commit", "-qm", msg)
				}
				eval.Git(t, dir, "checkout", "-qb", "feat/a", "main")
				commit("one\n", "feat: add one")
				commit("one\ntwo\n", "feat: add two")
				pr := must[*api.PR](t)(svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: add a", Description: "Closes " + issue, AgentName: "author"}))
				must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"}))
				eval.Git(t, dir, "checkout", "-q", "main")
				commit("main\n", "feat: say main")
				tip := eval.Git(t, dir, "rev-parse", "main")

				commits := pr.Revisions[0].Base + ".." + pr.Revisions[0].Head
				claude, bin := writerStandIn(t, strings.Replace(c.work, "PR", commits, 1), `{"replies":[],"question":"`+c.question+`"}`)
				got := must[[]api.RunResult](t)(svc.Run(ctx, []string{issue}, svc.ClaudeCode(claude)))[0]
				if got.Outcome != "waiting" || !strings.Contains(got.Why, c.why) {
					t.Fatalf("run: %+v, want it to wait because %q", got, c.why)
				}
				input, _ := os.ReadFile(filepath.Join(bin, "input.txt"))
				if !strings.Contains(string(input), "git cherry-pick "+commits) || !strings.Contains(string(input), "a.txt") {
					t.Errorf("the fixer got to read:\n%s", input)
				}
				if eval.Git(t, dir, "rev-parse", "main") != tip {
					t.Error("main moved")
				}
				pr = must[*api.PR](t)(svc.GetPR(ctx, pr.ID))
				if pr.Revision != c.revision {
					t.Fatalf("PR at revision %d, want %d", pr.Revision, c.revision)
				}
				if c.question != "" {
					// Alice's answer lets the next run try again, with both to read.
					if e := pr.Reviews[1].Escalation; e == nil || e.Question != c.question || len(pr.OpenEscalations) != 1 {
						t.Fatalf("reviews %+v, want the fixer's question", pr.Reviews)
					}
					must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve", Body: "It is main."}))
					must[[]api.RunResult](t)(svc.Run(ctx, []string{issue}, svc.ClaudeCode(claude)))
					input, _ := os.ReadFile(filepath.Join(bin, "input.txt"))
					if !strings.Contains(string(input), c.question) || !strings.Contains(string(input), "It is main.") {
						t.Errorf("in the next run the fixer got to read:\n%s", input)
					}
				}
				if c.revision == 1 {
					continue
				}
				rev := pr.Revisions[1]
				if file := eval.Git(t, dir, "show", rev.Head+":a.txt"); rev.Base != tip || file != "main\none\ntwo" || pr.State == "approved" {
					t.Errorf("revision %+v with %q, PR %s", rev, file, pr.State)
				}
			}
		})
	}
}
