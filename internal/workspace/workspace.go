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
	return w.clean(ctx, config.Dir, config.Dir+"/")
}

// clean reports an error when path, named what in the message, has changes
// that are not committed.
func (w *Workspace) clean(ctx context.Context, path, what string) error {
	out, err := w.git.Run(ctx, "", "status", "--porcelain", "--untracked-files=all", "--", path)
	if err != nil {
		return err
	}
	if out != "" {
		return fmt.Errorf("%s has uncommitted changes: commit or stash them, then run mint init again", what)
	}
	return nil
}

// gitignore is the repository's root ignore file.
const gitignore = ".gitignore"

// MissingIgnores returns the names that the root .gitignore does not list
// yet, as whole lines. Before any are missing it checks that .gitignore has
// no uncommitted changes, so mint never commits someone else's edits.
func (w *Workspace) MissingIgnores(ctx context.Context, names []string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(w.Root, gitignore))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	listed := map[string]bool{}
	for _, l := range strings.Split(string(data), "\n") {
		listed[strings.TrimSpace(l)] = true
	}
	var missing []string
	for _, n := range names {
		if !listed[n] {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		if err := w.clean(ctx, gitignore, gitignore); err != nil {
			return nil, err
		}
	}
	return missing, nil
}

// Ignore appends names, under a comment, to the root .gitignore and commits
// that file alone. It returns the new commit's SHA.
func (w *Workspace) Ignore(ctx context.Context, comment string, names []string, msg string) (string, error) {
	path := filepath.Join(w.Root, gitignore)
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	data = append(data, "# "+comment+"\n"+strings.Join(names, "\n")+"\n"...)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return w.commit(ctx, msg, gitignore)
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
	return w.commit(ctx, msg, config.Dir)
}

// commit commits the changes to path, and nothing else, on the current
// branch. It returns the new commit's SHA.
func (w *Workspace) commit(ctx context.Context, msg, path string) (string, error) {
	if _, err := w.git.Run(ctx, "", "add", "-A", "--", path); err != nil {
		return "", err
	}
	if _, err := w.git.Run(ctx, msg, "commit", "-q", "-F", "-", "--", path); err != nil {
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
