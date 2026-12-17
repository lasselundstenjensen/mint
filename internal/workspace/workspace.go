// Package workspace reads and commits mint's committed files in `.mint/` of
// the working tree. Config lives in the repository on every backend
// (R-MODE-02), so this is not part of a state backend.
package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lasselundstenjensen/mint/internal/config"
	"github.com/lasselundstenjensen/mint/internal/git"
)

// Workspace is the working tree of a git repository.
type Workspace struct {
	Root string
	git  *git.Git
}

// Open finds the root of the working tree that contains dir.
func Open(ctx context.Context, dir string) (*Workspace, error) {
	g := &git.Git{Dir: dir}
	root, err := g.Run(ctx, "", "rev-parse", "--show-toplevel")
	if err != nil || root == "" {
		return nil, fmt.Errorf("%s is not inside a git working tree: run mint inside a git repository (git init creates one)", dir)
	}
	return &Workspace{Root: root, git: &git.Git{Dir: root}}, nil
}

func (w *Workspace) dir() string { return filepath.Join(w.Root, config.Dir) }

// Read returns every regular file directly inside `.mint/`.
func (w *Workspace) Read() (config.Files, error) {
	entries, err := os.ReadDir(w.dir())
	if errors.Is(err, os.ErrNotExist) {
		return config.Files{}, nil
	}
	if err != nil {
		return nil, err
	}
	files := config.Files{}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(w.dir(), e.Name()))
		if err != nil {
			return nil, err
		}
		files[e.Name()] = data
	}
	return files, nil
}

// Clean reports an error when `.mint/` has changes that are not committed,
// so a migration never mixes its own changes with someone else's.
func (w *Workspace) Clean(ctx context.Context) error {
	out, err := w.git.Run(ctx, "", "status", "--porcelain", "--untracked-files=all", "--", config.Dir)
	if err != nil {
		return err
	}
	if out != "" {
		return fmt.Errorf("%s/ has uncommitted changes: commit or stash them, then run mint init again", config.Dir)
	}
	return nil
}

// Write makes `.mint/` hold exactly next, where prev is its current content.
func (w *Workspace) Write(prev, next config.Files) error {
	if err := os.MkdirAll(w.dir(), 0o755); err != nil {
		return err
	}
	for _, n := range next.Names() {
		if err := checkName(n); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(w.dir(), n), next[n], 0o644); err != nil {
			return err
		}
	}
	for n := range prev {
		if _, keep := next[n]; !keep {
			if err := os.Remove(filepath.Join(w.dir(), n)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	if len(next) == 0 {
		os.Remove(w.dir()) // only succeeds when empty
	}
	return nil
}

func checkName(n string) error {
	if n == "" || strings.ContainsAny(n, `/\`) || n == "." || n == ".." {
		return fmt.Errorf("invalid file name %q in %s/", n, config.Dir)
	}
	return nil
}

// Commit commits the changes to `.mint/`, and nothing else, on the current
// branch. It returns the new commit's SHA.
func (w *Workspace) Commit(ctx context.Context, msg string) (string, error) {
	if _, err := w.git.Run(ctx, "", "add", "-A", "--", config.Dir); err != nil {
		return "", err
	}
	if _, err := w.git.Run(ctx, msg, "commit", "-q", "-F", "-", "--", config.Dir); err != nil {
		var ge *git.GitError
		if errors.As(err, &ge) && strings.Contains(ge.Stderr, "Please tell me who you are") {
			return "", errors.New("git user.name and user.email are not set: run git config user.name and git config user.email")
		}
		return "", err
	}
	return w.git.Run(ctx, "", "rev-parse", "HEAD")
}

// Unstage drops staged changes to `.mint/` after a failed commit.
func (w *Workspace) Unstage(ctx context.Context) error {
	if _, err := w.git.Run(ctx, "", "rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		_, err := w.git.Run(ctx, "", "rm", "-r", "-q", "--cached", "--ignore-unmatch", "--", config.Dir)
		return err
	}
	_, err := w.git.Run(ctx, "", "reset", "-q", "--", config.Dir)
	return err
}
