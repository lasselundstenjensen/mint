package local

import (
	"context"
	"errors"
	"io/fs"
	"os"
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
	path, err := s.gitFile(ctx, "mint-last-sync")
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
	path, err := s.gitFile(ctx, "mint-last-sync")
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(at.UTC().Format(time.RFC3339)+"\n"), 0o644)
}
