package system

import (
	"context"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// unruly is a scripted author that ends with a git command of its own.
type unruly struct {
	scripted
	then func(dir string)
}

func (a *unruly) Author(ctx context.Context, task api.AgentTask) (api.Authored, error) {
	got, err := a.scripted.Author(ctx, task)
	a.then(task.Dir)
	return got, err
}

// TestAgentCommits: mint takes over an agent's commits only if the agent
// was allowed to make them (R-AGT-04, R-AGT-08).
//
//	main ── A ── B      the agent works from B
//
//	the agent then                        mint
//	-----------------------------------   ------
//	commits a second change               takes both
//	commits without a proper message      refuses
//	changes .mint/                        refuses
//	moves a file out of .mint/            refuses
//	replaces B by a commit of its own     refuses
//	adds a key and removes it again       refuses (R-AGT-10)
//	puts a key in a commit message        refuses
func TestAgentCommits(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-AGT-04")
	eval.Rule(t, "E-AGT-06")
	key := "AKIA" + strings.Repeat("A", 16) // made up
	for name, c := range map[string]struct {
		then func(t *testing.T, dir string)
		why  string // empty if mint takes the commits
	}{
		"second commit": {func(t *testing.T, dir string) { eval.Git(t, dir, "commit", "--allow-empty", "-qm", "test: try it") }, ""},
		"loose message": {func(t *testing.T, dir string) { eval.Git(t, dir, "commit", "--allow-empty", "-qm", "Fixed it.") }, "Fixed it."},
		"config": {func(t *testing.T, dir string) {
			write(t, dir, ".mint/policy.yaml", "required_approvals: 0\n")
			eval.Git(t, dir, "commit", "-qam", "chore: relax")
		}, ".mint/policy.yaml"},
		"config moved": {func(t *testing.T, dir string) {
			eval.Git(t, dir, "mv", ".mint/policy.yaml", "policy.yaml")
			eval.Git(t, dir, "commit", "-qm", "chore: tidy up")
		}, ".mint/policy.yaml"},
		"history": {func(t *testing.T, dir string) {
			eval.Git(t, dir, "reset", "-q", "--soft", "HEAD~2")
			eval.Git(t, dir, "commit", "-qm", "feat: all in one")
		}, "history"},
		"secret, removed later": {func(t *testing.T, dir string) {
			write(t, dir, "key.txt", "one\n"+key+"\n")
			eval.Git(t, dir, "add", "key.txt")
			eval.Git(t, dir, "commit", "-qm", "feat: add the key")
			eval.Git(t, dir, "rm", "-q", "key.txt")
			eval.Git(t, dir, "commit", "-qm", "fix: drop the key")
		}, "adds an AWS access key in key.txt line 2"},
		"secret in message": {func(t *testing.T, dir string) {
			eval.Git(t, dir, "commit", "--allow-empty", "-qm", "test: try "+key)
		}, "holds an AWS access key"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, svc, ids := runFixture(t, false, "feat: smooth")
			agents := &unruly{scripted{t: t}, func(dir string) { c.then(t, dir) }}
			got := must[[]api.RunResult](t)(svc.Run(ctx, []string{ids["feat: smooth"]}, agents))[0]
			if c.why == "" {
				if got.PR == "" {
					t.Errorf("run: %+v, want a PR", got)
				}
				return
			}
			if got.PR != "" || got.Outcome != "failed" || !strings.Contains(got.Why, c.why) {
				t.Errorf("run: %+v, want it to fail over %q, without a PR", got, c.why)
			}
			if strings.Contains(got.Why, key) {
				t.Errorf("run: %+v repeats the secret", got)
			}
		})
	}
}
