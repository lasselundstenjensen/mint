package local

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// SyncRemote implements core.Syncer (ADR 0009).
func (s *Store) SyncRemote(ctx context.Context) (string, error) {
	out, err := s.git.Run(ctx, "", "remote")
	if err != nil {
		return "", err
	}
	remotes := strings.Fields(out)
	if slices.Contains(remotes, "origin") {
		return "origin", nil
	}
	if len(remotes) == 1 {
		return remotes[0], nil
	}
	return "", nil
}

// LastSync implements core.Syncer.
func (s *Store) LastSync(ctx context.Context) (time.Time, error) {
	path, err := s.lastSyncFile(ctx)
	if err != nil {
		return time.Time{}, err
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return time.Parse(time.RFC3339, strings.TrimSpace(string(b)))
}

func (s *Store) saveLastSync(ctx context.Context, at time.Time) error {
	path, err := s.lastSyncFile(ctx)
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(at.UTC().Format(time.RFC3339)+"\n"), 0o644)
}

// lastSyncFile is inside .git: when this clone synced is nobody else's
// business. All worktrees of the clone share it.
func (s *Store) lastSyncFile(ctx context.Context) (string, error) {
	dir, err := s.git.Run(ctx, "", "rev-parse", "--path-format=absolute", "--git-common-dir")
	return filepath.Join(dir, "mint-last-sync"), err
}
