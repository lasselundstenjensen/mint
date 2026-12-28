package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/lasselundstenjensen/mint/internal/core"
)

// Verification is what Verify found on a branch (R-MRG-05).
type Verification struct {
	Checked int             `json:"checked"` // how many commits
	Flagged []FlaggedCommit `json:"flagged"` // oldest first; empty when all is well
}

// FlaggedCommit is a commit that did not come through review, and why.
type FlaggedCommit struct {
	Commit  string `json:"commit"`
	Subject string `json:"subject"`
	Reason  string `json:"reason"` // the first check it failed
}

// Verify checks every commit on a branch, or only those after since when
// it is given, for example the commit where mint came into use.
func (s *Service) Verify(ctx context.Context, branch, since string) (*Verification, error) {
	to, err := s.repo.Resolve(ctx, branch)
	if err != nil {
		return nil, fmt.Errorf("branch %s: %w", branch, ErrNotFound)
	}
	from := ""
	if since != "" {
		if from, err = s.repo.Resolve(ctx, since); err != nil {
			return nil, fmt.Errorf("commit %s: %w", since, ErrNotFound)
		}
	}
	commits, err := s.repo.Log(ctx, from, to)
	if err != nil {
		return nil, err
	}
	out := &Verification{Checked: len(commits), Flagged: []FlaggedCommit{}}
	for _, c := range commits {
		reason, err := s.bypassed(ctx, c)
		if err != nil {
			return nil, err
		}
		if reason != "" {
			subject, _, _ := strings.Cut(c.Message, "\n")
			out.Flagged = append(out.Flagged, FlaggedCommit{Commit: c.SHA, Subject: subject, Reason: reason})
		}
	}
	return out, nil
}

// bypassed says how a commit got around review, or "" when all holds:
//
//	mint committed it
//	the PR its trailers name landed it (see landedBy)
//	that PR was approved, and the trailers say by whom
//	what landed is the same patch as the approved revision
func (s *Service) bypassed(ctx context.Context, c core.Commit) (string, error) {
	if c.Committer != mintCommitter.Email {
		return "not committed by mint", nil
	}
	p, err := s.landedBy(ctx, c.SHA, c.Message)
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrRule) {
		return err.Error(), nil
	}
	if err != nil {
		return "", err
	}
	if p.Policy.RequiredApprovals > 0 && len(p.Approvers()) == 0 {
		return "nobody approved PR " + p.ID, nil
	}
	got, want := core.ParseTrailers(c.Message), core.TrailersFor(p, "")
	if got.Revision != want.Revision || !slices.Equal(got.ReviewedBy, want.ReviewedBy) {
		return "its trailers do not match the review of PR " + p.ID, nil
	}
	same, err := s.samePatch(ctx, p.Current(), *p.Landed)
	if err != nil {
		return "", fmt.Errorf("comparing PR %s with what landed: %w: fetch its source branch, then verify again", p.ID, err)
	}
	if !same {
		return "its patch is not the one approved in PR " + p.ID, nil
	}
	return "", nil
}

// samePatch reports whether a landing carries the patch of the approved
// revision: per commit, or as a whole when it was squashed (R-MRG-06).
func (s *Service) samePatch(ctx context.Context, rev core.Revision, l core.Landing) (bool, error) {
	if l.Strategy == core.StrategySquash {
		reviewed, err := s.repo.CombinedPatchID(ctx, rev.Base, rev.Head)
		if err != nil {
			return false, err
		}
		landed, err := s.repo.CombinedPatchID(ctx, l.From, l.To)
		return reviewed == landed, err
	}
	reviewed, err := s.repo.PatchIDs(ctx, rev.Base, rev.Head)
	if err != nil {
		return false, err
	}
	landed, err := s.repo.PatchIDs(ctx, l.From, l.To)
	return core.PatchEquivalent(reviewed, landed), err
}
