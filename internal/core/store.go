package core

import (
	"context"
	"errors"
)

// ErrNotFound is returned when a PR does not exist.
var ErrNotFound = errors.New("not found")

// Store is the state backend contract (R-ARCH-01, R-ARCH-06). Every backend
// implements it; the core and service API know nothing else about storage.
type Store interface {
	// Append adds records to a PR's history, creating the PR when the first
	// record is RecordOpened. Records are never changed or removed.
	Append(ctx context.Context, pr string, recs ...Record) error
	// Records returns all records of a PR, or ErrNotFound.
	Records(ctx context.Context, pr string) ([]Record, error)
	// List returns the IDs of all PRs.
	List(ctx context.Context) ([]string, error)
}

// Repo answers questions about the code repository the PRs are about.
type Repo interface {
	// Resolve returns the commit SHA a branch or revision points at.
	Resolve(ctx context.Context, rev string) (string, error)
	// MergeBase returns the best common ancestor of two commits.
	MergeBase(ctx context.Context, a, b string) (string, error)
	// CurrentBranch returns the checked-out branch name.
	CurrentBranch(ctx context.Context) (string, error)
	// Identity returns the configured user.
	Identity(ctx context.Context) (name, email string, err error)
}
