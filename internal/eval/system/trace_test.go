package system

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestTrace finds the review behind each commit on main, offline: the
// commit's trailers name the PR, and the PR's landing lists the commit
// (R-MRG-04). See landFixture; Bob approves and the PR lands:
//
//	main:   init ── setup ── m1 ── x' ── c1'
//	                          │     └─────┴── the PR, revision 1, approved by Bob
//	                          └── not landed by mint: not found
//
// Alice then copies the trailers of c1' onto a commit of her own. Its
// trailers name the PR, but the PR never landed it, so it is refused.
func TestTrace(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-MRG-03") {
		t.Run(backend, func(t *testing.T) {
			dir, svc, pr, _ := landFixture(t, "a\n")
			must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"}))
			landed := must[*api.PR](t)(svc.Land(ctx, api.LandInput{PR: pr.ID}))

			for _, rev := range append(slices.Clone(landed.Landing.Commits), "main") {
				got := must[*api.Trace](t)(svc.Trace(ctx, rev))
				if got.Commit != eval.Git(t, dir, "rev-parse", rev) || got.PR.ID != pr.ID || got.Revision != 1 ||
					!slices.Equal(got.Approvers, []string{"Bob <bob@example.com>"}) || len(got.PR.Reviews) != 1 {
					t.Errorf("trace %s: commit %s, PR %s, revision %d, approvers %v, %d reviews",
						rev, got.Commit, got.PR.ID, got.Revision, got.Approvers, len(got.PR.Reviews))
				}
			}

			if _, err := svc.Trace(ctx, "main~2"); !errors.Is(err, api.ErrNotFound) {
				t.Errorf("a commit from before the PR: %v, want not found", err)
			}
			if _, err := svc.Trace(ctx, "nope"); !errors.Is(err, api.ErrNotFound) {
				t.Errorf("no such commit: %v, want not found", err)
			}

			message := eval.Git(t, dir, "show", "-s", "--format=%B", "main")
			eval.Git(t, dir, "commit", "-q", "--allow-empty", "-m", message)
			if _, err := svc.Trace(ctx, "HEAD"); !errors.Is(err, api.ErrRule) || !strings.Contains(err.Error(), "did not land") {
				t.Errorf("copied trailers: %v, want refused", err)
			}
		})
	}
}
