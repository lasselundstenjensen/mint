package local

import (
	"context"
	"os"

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
