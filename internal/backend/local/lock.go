package local

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// LockPrefix is where landing locks live, one per target branch (ADR 0006).
const LockPrefix = "refs/mint/lock/"

// Lock takes the landing lock of a target branch and returns a function
// that releases it. It waits while another lander holds the lock, and
// breaks a lock taken more than staleAfter ago, which a crashed lander
// left behind. It gives up when ctx ends.
//
// The lock is a ref pointing at a blob that names the holder and the time
// it was taken. Taking, breaking and releasing it are compare-and-swap ref
// updates, so two landers never both hold it.
func (s *Store) Lock(ctx context.Context, branch, holder string, staleAfter time.Duration) (func(context.Context) error, error) {
	ref := LockPrefix + branch
	gaveUp := func() error { return fmt.Errorf("waiting for the landing lock of %s: %w", branch, ctx.Err()) }
	for wait := time.Millisecond; ; wait = min(2*wait, 100*time.Millisecond) {
		now := time.Now().UTC()
		mine, err := s.git.Run(ctx, fmt.Sprintf("holder %s\nat %s\n", holder, now.Format(time.RFC3339Nano)),
			"hash-object", "-w", "--stdin")
		if ctx.Err() != nil {
			return nil, gaveUp()
		} else if err != nil {
			return nil, err
		}
		held, at, err := s.lockHolder(ctx, ref)
		if ctx.Err() != nil {
			return nil, gaveUp()
		} else if err != nil {
			return nil, err
		}
		old := strings.Repeat("0", 40) // free: the ref must not exist
		if held != "" {
			old = held
		}
		if held == "" || now.Sub(at) > staleAfter {
			if _, err := s.git.Run(ctx, "", "update-ref", ref, mine, old); err == nil {
				return func(ctx context.Context) error { return s.unlock(ctx, ref, mine) }, nil
			}
		}
		select {
		case <-ctx.Done():
			return nil, gaveUp()
		case <-time.After(wait):
		}
	}
}

// lockHolder returns the blob a lock ref points at and when it was taken,
// or "" when the lock is free.
func (s *Store) lockHolder(ctx context.Context, ref string) (string, time.Time, error) {
	blob, err := s.tip(ctx, ref)
	if err != nil || blob == "" {
		return "", time.Time{}, err
	}
	content, err := s.git.Run(ctx, "", "cat-file", "blob", blob)
	if err != nil {
		return "", time.Time{}, err
	}
	for _, line := range strings.Split(content, "\n") {
		if v, ok := strings.CutPrefix(line, "at "); ok {
			at, err := time.Parse(time.RFC3339Nano, v)
			return blob, at, err
		}
	}
	return "", time.Time{}, fmt.Errorf("lock %s: no time in %s", ref, blob)
}

// unlock deletes the lock ref only if it still points at the holder's blob.
func (s *Store) unlock(ctx context.Context, ref, mine string) error {
	if _, err := s.git.Run(ctx, "", "update-ref", "-d", ref, mine); err != nil {
		return fmt.Errorf("releasing %s: the lock was broken as stale and is held by another lander: %w", ref, err)
	}
	return nil
}
