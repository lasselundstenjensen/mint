package api

import (
	"context"
	"fmt"
	"slices"

	"github.com/lasselundstenjensen/mint/internal/core"
)

// Trace is the review behind a commit on a target branch (R-MRG-04).
type Trace struct {
	Commit    string   `json:"commit"`
	Revision  int      `json:"revision"`  // the approved revision that landed
	Approvers []string `json:"approvers"` // "Name <email>"
	PR        *PR      `json:"pr"`        // with all its revisions and reviews
}

// Trace finds the PR that landed a commit, named by SHA or any other git
// revision. The commit's trailers name the PR; its landing record must
// list the commit, since anyone can copy trailers.
//
//	no such commit, or no trailers    not found
//	the PR did not land this commit   rule violation
func (s *Service) Trace(ctx context.Context, rev string) (*Trace, error) {
	sha, err := s.repo.Resolve(ctx, rev)
	if err != nil {
		return nil, fmt.Errorf("commit %s: %w", rev, ErrNotFound)
	}
	message, err := s.repo.Message(ctx, sha)
	if err != nil {
		return nil, err
	}
	id := core.ParseTrailers(message).PR
	if id == "" {
		return nil, fmt.Errorf("PR of commit %s: %w: it has no Mint-PR trailer, so mint did not land it", sha, ErrNotFound)
	}
	pr, err := s.GetPR(ctx, id)
	if err != nil {
		return nil, err
	}
	if pr.Landing == nil || !slices.Contains(pr.Landing.Commits, sha) {
		return nil, fmt.Errorf("%w: commit %s names PR %s, but that PR did not land it", ErrRule, sha, pr.ID)
	}
	return &Trace{Commit: sha, Revision: pr.Landing.Revision, Approvers: pr.Landing.Approvers, PR: pr}, nil
}
