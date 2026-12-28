package local

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"

	"github.com/lasselundstenjensen/mint/internal/core"
)

// A run holds an operating system lock on .git/mint-run.lock. The lock ends
// with the process, so a crashed run never blocks the next one. The issue
// it works on is in .git/mint-run, a file of its own because some systems
// let nobody read a locked file. All worktrees of the clone share both.
const (
	runLockFile  = "mint-run.lock"
	runIssueFile = "mint-run"
)

// StartRun implements core.RunLocker.
func (s *Store) StartRun(ctx context.Context) (func() error, error) {
	lockPath, err := s.gitFile(ctx, runLockFile)
	if err != nil {
		return nil, err
	}
	lock := flock.New(lockPath)
	// Wait a little: Running takes the lock for a moment too.
	short, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if _, err := lock.TryLockContext(short, 20*time.Millisecond); err != nil {
		if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
			return nil, core.ErrRunning
		}
		return nil, err
	}
	if err := s.WorkingOn(ctx, ""); err != nil { // not what a crashed run left there
		return nil, errors.Join(err, lock.Unlock())
	}
	return lock.Unlock, nil
}

// WorkingOn implements core.RunLocker.
func (s *Store) WorkingOn(ctx context.Context, issue string) error {
	path, err := s.gitFile(ctx, runIssueFile)
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(issue), 0o644)
}

// Running implements core.RunLocker.
func (s *Store) Running(ctx context.Context) (bool, string, error) {
	lockPath, err := s.gitFile(ctx, runLockFile)
	if err != nil {
		return false, "", err
	}
	if _, err := os.Stat(lockPath); errors.Is(err, fs.ErrNotExist) {
		return false, "", nil // no run yet; asking creates no files
	}
	lock := flock.New(lockPath)
	free, err := lock.TryRLock()
	if err != nil {
		return false, "", err
	}
	if free {
		return false, "", lock.Unlock()
	}
	issuePath, err := s.gitFile(ctx, runIssueFile)
	if err != nil {
		return true, "", err
	}
	issue, err := os.ReadFile(issuePath)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return true, string(issue), err
}

// LogRun implements core.RunLogger. The logs stay on this machine, and only
// this user can read them: they can hold secrets (ADR 0011).
func (s *Store) LogRun(ctx context.Context, run string, log []byte) error {
	path, err := s.gitFile(ctx, filepath.Join("mint", "runs", run+".json"))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, log, 0o600)
}

// gitFile is the path of a file inside .git: what is in it is about this
// clone and nobody else's business. All worktrees of the clone share it.
func (s *Store) gitFile(ctx context.Context, name string) (string, error) {
	dir, err := s.git.Run(ctx, "", "rev-parse", "--path-format=absolute", "--git-common-dir")
	return filepath.Join(dir, name), err
}
