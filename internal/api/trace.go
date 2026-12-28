package api

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/lasselundstenjensen/mint/internal/core"
)

// Trace finds the PR that landed a commit, named by SHA or any other git
// revision, with its revisions, reviews and landing (R-MRG-04).
func (s *Service) Trace(ctx context.Context, rev string) (*PR, error) {
	sha, err := s.repo.Resolve(ctx, rev)
	if err != nil {
		return nil, fmt.Errorf("commit %s: %w", rev, ErrNotFound)
	}
	message, err := s.repo.Message(ctx, sha)
	if err != nil {
		return nil, err
	}
	p, err := s.landedBy(ctx, sha, message)
	if err != nil {
		return nil, fmt.Errorf("commit %s: %w", rev, err)
	}
	return s.GetPR(ctx, p.ID)
}

// landedBy returns the PR that landed a commit. The commit's trailers name
// the PR; its landing must list the commit, since anyone can copy trailers.
//
//	no trailers, or no such PR        not found
//	the PR did not land this commit   rule violation
func (s *Service) landedBy(ctx context.Context, sha, message string) (*core.PR, error) {
	id := core.ParseTrailers(message).PR
	if id == "" {
		return nil, fmt.Errorf("%w: no Mint-PR trailer, so mint did not land it", ErrNotFound)
	}
	p, err := s.load(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return nil, fmt.Errorf("%w: there is no PR %s, which its trailers name", ErrNotFound, id)
	}
	if err != nil {
		return nil, err
	}
	if p.Landed == nil || !slices.Contains(p.Landed.Commits, sha) {
		return nil, fmt.Errorf("%w: its trailers name PR %s, but that PR did not land it", ErrRule, id)
	}
	return p, nil
}
