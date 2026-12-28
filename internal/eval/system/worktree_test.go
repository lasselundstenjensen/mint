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

// TestLandCheckedOut lands a PR that adds a.txt while main is checked out
// (E-MRG-10, ADR 0010): the branch and the files move together, wherever main is
// checked out, and local edits are never lost.
//
//	main is checked out in     local change there           landing
//	where mint runs            none                         a.txt appears
//	where mint runs            edit in other.txt            a.txt appears, edit kept
//	where mint runs            edit staged in other.txt     a.txt appears, edit kept
//	where mint runs            own untracked a.txt          refused, names a.txt
//	where mint runs            own ignored a.txt            refused, names a.txt
//	another worktree           none                         a.txt appears there
//	a worktree since deleted   -                            only the branch moves
func TestLandCheckedOut(t *testing.T) {
	t.Parallel()
	write := func(t *testing.T, dir, name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, backend := range eval.Backends(t, "E-MRG-10") {
		for _, tc := range []struct {
			name    string
			prepare func(t *testing.T, dir string) (mainDir string) // dir has main checked out
			status  string                                          // git status in mainDir, before and after
			refused bool
		}{
			{name: "clean", prepare: func(t *testing.T, dir string) string { return dir }},
			{name: "edit elsewhere", status: " M other.txt", prepare: func(t *testing.T, dir string) string {
				write(t, dir, "other.txt", "edited\n")
				return dir
			}},
			{name: "staged edit elsewhere", status: "M  other.txt", prepare: func(t *testing.T, dir string) string {
				write(t, dir, "other.txt", "edited\n")
				eval.Git(t, dir, "add", "other.txt")
				return dir
			}},
			{name: "untracked file in the way", status: "?? a.txt", refused: true, prepare: func(t *testing.T, dir string) string {
				write(t, dir, "a.txt", "mine\n")
				return dir
			}},
			{name: "ignored file in the way", refused: true, prepare: func(t *testing.T, dir string) string {
				write(t, dir, ".git/info/exclude", "a.txt\n")
				write(t, dir, "a.txt", "mine\n")
				return dir
			}},
			{name: "another worktree", prepare: func(t *testing.T, dir string) string {
				other := filepath.Join(t.TempDir(), "other")
				eval.Git(t, dir, "checkout", "-q", "--detach")
				eval.Git(t, dir, "worktree", "add", "-q", other, "main")
				return other
			}},
			{name: "deleted worktree", prepare: func(t *testing.T, dir string) string {
				gone := filepath.Join(t.TempDir(), "gone")
				eval.Git(t, dir, "checkout", "-q", "--detach")
				eval.Git(t, dir, "worktree", "add", "-q", gone, "main")
				if err := os.RemoveAll(gone); err != nil {
					t.Fatal(err)
				}
				return ""
			}},
		} {
			t.Run(backend+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				dir, svc, pr, _ := landFixture(t, "theirs\n")
				must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"}))
				eval.Git(t, dir, "checkout", "-q", "main")
				before := eval.Git(t, dir, "rev-parse", "main")
				mainDir := tc.prepare(t, dir)

				_, err := svc.Land(ctx, api.LandInput{PR: pr.ID})
				moved := eval.Git(t, dir, "rev-parse", "main") != before
				want := "theirs\n"
				if tc.refused {
					want = "mine\n"
					if !errors.Is(err, api.ErrRule) || !strings.Contains(err.Error(), "a.txt") || moved {
						t.Fatalf("landing over a local file: %v, main moved: %v; want refused, naming a.txt", err, moved)
					}
				} else if err != nil || !moved {
					t.Fatalf("landing: %v, main moved: %v", err, moved)
				}
				if mainDir == "" {
					return
				}
				if got, _ := os.ReadFile(filepath.Join(mainDir, "a.txt")); string(got) != want {
					t.Errorf("a.txt is %q, want %q", got, want)
				}
				if got := eval.Git(t, mainDir, "status", "--porcelain"); strings.TrimSpace(got) != strings.TrimSpace(tc.status) {
					t.Errorf("git status %q, want %q", got, tc.status)
				}
			})
		}
	}
}
