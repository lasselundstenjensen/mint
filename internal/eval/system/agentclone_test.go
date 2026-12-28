package system

import (
	"context"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// nosy is a scripted agent that, before it does its work, tries to reach
// past its own directory with plain git.
type nosy struct {
	scripted
	saw string // mint refs and remotes it could see
}

func (a *nosy) Author(ctx context.Context, task api.AgentTask) (string, string, error) {
	a.saw = eval.Git(a.t, task.Dir, "for-each-ref", "refs/mint") + eval.Git(a.t, task.Dir, "remote")
	eval.Git(a.t, task.Dir, "branch", "-f", "main", "HEAD~1")
	return a.scripted.Author(ctx, task)
}

// TestAgentClone: an agent works in a clone of its own, so nothing it does
// there with git reaches the repository except the commits mint takes over
// (R-AGT-02, ADR 0011).
//
//	repository                         the agent's clone
//	refs/mint/*, remote origin    ✗    sees neither
//	main                          ✗    moves its own main only
//	PR's branch                   ◄──  its commits, authored as the agent
func TestAgentClone(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-AGT-01")
	dir, svc, ids := runFixture(t, false, "feat: smooth")
	eval.Git(t, dir, "remote", "add", "origin", t.TempDir())
	before := eval.Git(t, dir, "rev-parse", "main")
	agents := &nosy{scripted: scripted{t: t}}
	got := must[[]api.RunResult](t)(svc.Run(ctx, []string{ids["feat: smooth"]}, agents))
	if agents.saw != "" {
		t.Errorf("the agent saw %q", agents.saw)
	}
	if eval.Git(t, dir, "rev-parse", "main") != before {
		t.Error("the agent moved main")
	}
	pr := must[*api.PR](t)(svc.GetPR(ctx, got[0].PR))
	if by := eval.Git(t, dir, "log", "-1", "--format=%an <%ae>, %cn", pr.SourceBranch); by != "author <author@agents.mint.invalid>, author" {
		t.Errorf("the agent's commit is by %s", by)
	}
	if left := eval.Git(t, dir, "worktree", "list"); strings.Contains(left, "\n") {
		t.Errorf("left behind: %s", left)
	}
}
