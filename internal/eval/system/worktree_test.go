package system

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestLandFromAnotherWorktree: worktrees of one clone share branches and
// records, so a landing in one must not move a branch under the files of
// another.
//
//	where main is checked out      landing from worktree "other"
//	the first worktree             refused, names that directory
//	a worktree deleted since       lands
func TestLandFromAnotherWorktree(t *testing.T) {
	t.Parallel()
	for _, backend := range eval.Backends(t, "E-MRG-02") {
		dir, svc, pr, _ := landFixture(t, "a\n")
		must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"}))
		eval.Git(t, dir, "checkout", "-q", "main")
		before := eval.Git(t, dir, "rev-parse", "main")
		other := filepath.Join(t.TempDir(), "other")
		eval.Git(t, dir, "worktree", "add", "-q", "-b", "other", other, "main")
		fromOther := must[*api.Service](t)(api.Open(ctx, other))

		_, err := fromOther.Land(ctx, api.LandInput{PR: pr.ID})
		if !errors.Is(err, api.ErrRule) || !strings.Contains(err.Error(), filepath.Base(dir)) {
			t.Errorf("%s: main checked out in the first worktree: %v, want refused, naming it", backend, err)
		}
		if eval.Git(t, dir, "rev-parse", "main") != before || eval.Git(t, dir, "status", "--porcelain") != "" {
			t.Errorf("%s: the refused landing changed the first worktree", backend)
		}

		gone := filepath.Join(t.TempDir(), "gone")
		eval.Git(t, dir, "checkout", "-q", "--detach")
		eval.Git(t, dir, "worktree", "add", "-q", gone, "main")
		if err := os.RemoveAll(gone); err != nil {
			t.Fatal(err)
		}
		must[*api.PR](t)(fromOther.Land(ctx, api.LandInput{PR: pr.ID}))
	}
}
