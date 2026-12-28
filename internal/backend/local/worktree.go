package local

import (
	"context"
	"os"
	"slices"
	"strings"

	"github.com/lasselundstenjensen/mint/internal/git"
)

// Worktree implements core.Repo with git worktree, in a fresh temporary
// directory, so the repository's own working tree, index and HEAD stay
// untouched.
func (s *Store) Worktree(ctx context.Context, commit string) (string, func(context.Context) error, error) {
	dir, err := os.MkdirTemp("", "mint-worktree-")
	if err != nil {
		return "", nil, err
	}
	if _, err := s.git.Run(ctx, "", "worktree", "add", "--detach", "--quiet", dir, commit); err != nil {
		os.RemoveAll(dir)
		return "", nil, err
	}
	remove := func(ctx context.Context) error {
		_, err := s.git.Run(ctx, "", "worktree", "remove", "--force", dir)
		return err
	}
	return dir, remove, nil
}

// WorktreeHead implements core.Repo.
func (s *Store) WorktreeHead(ctx context.Context, dir string) (string, error) {
	return (&git.Git{Dir: dir, Env: s.git.Env}).Run(ctx, "", "rev-parse", "--verify", "HEAD")
}

// CheckedOutIn implements core.Repo. It skips worktrees whose directory is
// gone, which git lists until it prunes them.
func (s *Store) CheckedOutIn(ctx context.Context, branch string) (string, error) {
	out, err := s.git.Run(ctx, "", "worktree", "list", "--porcelain")
	if err != nil {
		return "", err
	}
	// One block of lines per worktree: "worktree DIR", "branch REF", ...
	for _, block := range strings.Split(out, "\n\n") {
		lines := strings.Split(block, "\n")
		dir := strings.TrimPrefix(lines[0], "worktree ")
		if !slices.Contains(lines, "branch refs/heads/"+branch) {
			continue
		}
		if _, err := os.Stat(dir); err == nil {
			return dir, nil
		}
	}
	return "", nil
}
