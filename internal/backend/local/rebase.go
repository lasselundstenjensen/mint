package local

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/lasselundstenjensen/mint/internal/core"
	"github.com/lasselundstenjensen/mint/internal/git"
)

// Rebase implements core.Repo with git merge-tree and commit-tree, so the
// working tree, index and HEAD are never touched (ADR 0010).
//
//	for each commit C (parent P) in Base..Head, oldest first:
//	  tree  = merge-tree --merge-base P  <new tip> C    conflict → stop
//	  tip   = commit-tree tree -p <new tip>             C's author, mint committer
func (s *Store) Rebase(ctx context.Context, r core.Rebase) ([]string, error) {
	commits, err := s.git.Run(ctx, "", "rev-list", "--reverse", "--parents", r.Base+".."+r.Head)
	if err != nil {
		return nil, err
	}
	tip := r.Onto
	var out []string
	for _, line := range strings.Split(commits, "\n") {
		if line == "" {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 2 {
			return nil, fmt.Errorf("%w: commit %s is a merge or a root commit; mint lands linear history only", core.ErrRule, f[0])
		}
		commit, parent := f[0], f[1]
		tree, err := s.mergeTree(ctx, parent, tip, commit)
		if err != nil {
			return nil, err
		}
		if tip, err = s.recommit(ctx, commit, tree, tip, r); err != nil {
			return nil, err
		}
		out = append(out, tip)
	}
	return out, nil
}

// Squash implements core.Repo: one merge-tree over the whole range, then
// one commit-tree on the target tip.
func (s *Store) Squash(ctx context.Context, sq core.Squash) (string, error) {
	tree, err := s.mergeTree(ctx, sq.Base, sq.Onto, sq.Head)
	if err != nil {
		return "", err
	}
	env := []string{
		"GIT_AUTHOR_NAME=" + sq.Author.Name, "GIT_AUTHOR_EMAIL=" + sq.Author.Email,
		"GIT_COMMITTER_NAME=" + sq.Committer.Name, "GIT_COMMITTER_EMAIL=" + sq.Committer.Email,
	}
	return s.git.RunEnv(ctx, env, sq.Message, "commit-tree", tree, "-p", sq.Onto)
}

// mergeTree applies the change from parent to commit on top of tip and
// returns the resulting tree.
func (s *Store) mergeTree(ctx context.Context, parent, tip, commit string) (string, error) {
	out, err := s.git.RunRaw(ctx, nil, "", "merge-tree", "--write-tree", "--name-only", "--no-messages",
		"--merge-base", parent, tip, commit)
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	var ge *git.GitError
	if errors.As(err, &ge) && len(lines) > 1 { // exit 1: tree, then conflicted files
		return "", fmt.Errorf("%w: commit %s does not apply to %s; resolve it on the source branch: %s",
			core.ErrNotApplicable, commit, tip, strings.Join(lines[1:], ", "))
	}
	if err != nil {
		return "", err
	}
	return lines[0], nil
}

// recommit writes tree as a new commit on parent with the original
// commit's author and date, mint as committer and the built message.
func (s *Store) recommit(ctx context.Context, orig, tree, parent string, r core.Rebase) (string, error) {
	info, err := s.git.Run(ctx, "", "show", "-s", "--format=%an%x00%ae%x00%aI", orig)
	if err != nil {
		return "", err
	}
	author := strings.Split(info, "\x00")
	if len(author) != 3 {
		return "", fmt.Errorf("commit %s: unexpected author %q", orig, info)
	}
	msg, err := s.git.RunRaw(ctx, nil, "", "show", "-s", "--format=%B", orig)
	if err != nil {
		return "", err
	}
	env := []string{
		"GIT_AUTHOR_NAME=" + author[0], "GIT_AUTHOR_EMAIL=" + author[1], "GIT_AUTHOR_DATE=" + author[2],
		"GIT_COMMITTER_NAME=" + r.Committer.Name, "GIT_COMMITTER_EMAIL=" + r.Committer.Email,
	}
	return s.git.RunEnv(ctx, env, r.Message(strings.TrimRight(msg, "\n")+"\n", author[1]), "commit-tree", tree, "-p", parent)
}

// UpdateBranch implements core.Repo with a compare-and-swap update-ref, or
// a fast-forward merge in the worktree that has the branch checked out.
func (s *Store) UpdateBranch(ctx context.Context, branch, new, old string) error {
	dir, err := s.CheckedOutIn(ctx, branch)
	if err != nil {
		return err
	}
	if dir != "" {
		return s.fastForward(ctx, dir, branch, new, old)
	}
	if _, err := s.git.Run(ctx, "", "update-ref", "refs/heads/"+branch, new, old); err != nil {
		return fmt.Errorf("%w: %s moved while landing; land again", core.ErrConflict, branch)
	}
	return nil
}

// fastForward moves the branch checked out in dir, and its files, from old
// to new. git refuses, naming the files, when that would overwrite local
// edits. Once started it is not stopped halfway: that could leave new files
// under the old commit.
func (s *Store) fastForward(ctx context.Context, dir, branch, new, old string) error {
	wt := &git.Git{Dir: dir, Env: s.git.Env}
	if head, err := wt.Run(ctx, "", "rev-parse", "--verify", "HEAD"); err != nil || head != old {
		return fmt.Errorf("%w: %s moved while landing; land again", core.ErrConflict, branch)
	}
	_, err := wt.Run(context.WithoutCancel(ctx), "", "merge", "--ff-only", "--no-autostash", "--no-overwrite-ignore", "--quiet", new)
	var failed *git.GitError
	if errors.As(err, &failed) {
		return fmt.Errorf("%w: %s is checked out in %s and git could not update its files, so nothing moved: %s", core.ErrRule, branch, dir, failed.Stderr)
	}
	return err
}

// KeepRebased implements core.Repo with a create-only update-ref.
func (s *Store) KeepRebased(ctx context.Context, pr string, revision int, head string) (string, error) {
	ref := fmt.Sprintf("refs/mint/rebased/%s/%d", pr, revision)
	if _, err := s.git.Run(ctx, "", "update-ref", ref, head, strings.Repeat("0", len(head))); err != nil {
		return "", fmt.Errorf("%w: %s already exists", core.ErrConflict, ref)
	}
	return ref, nil
}
