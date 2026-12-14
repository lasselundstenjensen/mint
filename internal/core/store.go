package core

import (
	"context"
	"errors"
)

// ErrNotFound is returned when a PR or issue does not exist.
var ErrNotFound = errors.New("not found")

// Store is the state backend contract (R-ARCH-01, R-ARCH-06). Every backend
// implements it; the core and service API know nothing else about storage.
type Store interface {
	// Append adds records to an item's history, creating the item when the
	// first record creates it (Record.Creates). Records are never changed or
	// removed.
	Append(ctx context.Context, kind Kind, id string, recs ...Record) error
	// Records returns all records of an item, or ErrNotFound.
	Records(ctx context.Context, kind Kind, id string) ([]Record, error)
	// List returns the IDs of all items of a kind, oldest first.
	List(ctx context.Context, kind Kind) ([]string, error)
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
