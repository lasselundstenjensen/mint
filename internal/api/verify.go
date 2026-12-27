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
	Commit  string   `json:"commit"`
	Subject string   `json:"subject"`
	Reasons []string `json:"reasons"`
}

// Verify checks every commit on a branch, or only those after since when
// it is given, for example the commit where mint came into use. A commit
// is flagged unless all of this holds:
//
//	mint committed it
//	its trailers are the ones mint writes for its PR
//	that PR was approved, and its landing lists the commit
//	the landing carries the same patch as the approved revision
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
	landings := map[string]landing{}
	for _, c := range commits {
		var reasons []string
		if c.Committer != mintCommitter.Email {
			reasons = append(reasons, "not committed by mint")
		}
		t := core.ParseTrailers(c.Message)
		if t.PR == "" {
			reasons = append(reasons, "no Mint-PR trailer")
		} else {
			l, seen := landings[t.PR]
			if !seen {
				if l, err = s.checkLanding(ctx, t.PR); err != nil {
					return nil, err
				}
				landings[t.PR] = l
			}
			reasons = append(reasons, l.reasons(c.SHA, t)...)
		}
		if len(reasons) > 0 {
			subject, _, _ := strings.Cut(c.Message, "\n")
			out.Flagged = append(out.Flagged, FlaggedCommit{Commit: c.SHA, Subject: subject, Reasons: reasons})
		}
	}
	return out, nil
}

// landing is a PR as Verify sees it: what is wrong with how it landed, and
// what its commits must look like.
type landing struct {
	problems []string
	commits  []string
	trailers core.Trailers
}

// reasons says why a commit with trailers t does not belong to l.
func (l landing) reasons(sha string, t core.Trailers) []string {
	if !slices.Contains(l.commits, sha) {
		return append(slices.Clone(l.problems), "PR "+t.PR+" did not land it")
	}
	out := slices.Clone(l.problems)
	if t.Revision != l.trailers.Revision || !slices.Equal(t.ReviewedBy, l.trailers.ReviewedBy) {
		out = append(out, "its trailers do not match the review of PR "+t.PR)
	}
	return out
}

// checkLanding checks the PR named by a trailer, and that it landed the
// patch that was approved.
func (s *Service) checkLanding(ctx context.Context, id string) (landing, error) {
	p, err := s.load(ctx, id)
	if errors.Is(err, core.ErrNotFound) {
		return landing{problems: []string{"there is no PR " + id}}, nil
	}
	if err != nil {
		return landing{}, err
	}
	if p.Landed == nil {
		return landing{}, nil
	}
	l := landing{commits: p.Landed.Commits, trailers: core.TrailersFor(p, "")}
	if p.Policy.RequiredApprovals > 0 && len(p.Approvers()) == 0 {
		l.problems = append(l.problems, "nobody approved PR "+id)
	}
	same, err := s.samePatch(ctx, p.Current(), *p.Landed)
	if err != nil {
		return landing{}, fmt.Errorf("comparing PR %s with what landed: %w: fetch its source branch, then verify again", id, err)
	}
	if !same {
		l.problems = append(l.problems, "its patch is not the one approved in PR "+id)
	}
	return l, nil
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
