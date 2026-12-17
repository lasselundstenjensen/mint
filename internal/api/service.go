package api

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/lasselundstenjensen/mint/internal/config"
	"github.com/lasselundstenjensen/mint/internal/core"
)

// Service is the in-process service API (R-ARCH-05). An HTTP/JSON transport
// for the v2 UI will wrap the same methods.
type Service struct {
	store  core.Store
	repo   core.Repo
	now    func() time.Time
	config *config.Set
}

// New returns a service on any backend with the default config. Use Open
// for a repository's own config and backend.
func New(store core.Store, repo core.Repo) *Service {
	return &Service{store: store, repo: repo, now: func() time.Time { return time.Now().UTC() },
		config: &config.Set{Config: config.Config{Layout: config.Layout, Backend: "local"}, Policy: config.DefaultPolicy(),
			Labels: config.Labels{Labels: []config.Label{{Name: config.FactoryLabel}}}}}
}

// ErrRule marks errors caused by mint's rules rather than by failures.
var ErrRule = core.ErrRule

// ErrNotFound marks a missing PR.
var ErrNotFound = core.ErrNotFound

func (s *Service) actor(ctx context.Context, agent string) (core.Actor, error) {
	name, email, err := s.repo.Identity(ctx)
	if err != nil {
		return core.Actor{}, err
	}
	if agent != "" {
		return core.Actor{Name: agent, Email: email, Kind: core.Agent}, nil
	}
	return core.Actor{Name: name, Email: email, Kind: core.Human}, nil
}

// OpenPR opens a PR for the source branch against the target branch.
func (s *Service) OpenPR(ctx context.Context, in OpenPRInput) (*PR, error) {
	if in.SourceBranch == "" {
		b, err := s.repo.CurrentBranch(ctx)
		if err != nil {
			return nil, err
		}
		in.SourceBranch = b
	}
	if in.TargetBranch == "" {
		in.TargetBranch = "main"
	}
	head, err := s.repo.Resolve(ctx, in.SourceBranch)
	if err != nil {
		return nil, err
	}
	target, err := s.repo.Resolve(ctx, in.TargetBranch)
	if err != nil {
		return nil, err
	}
	base, err := s.repo.MergeBase(ctx, target, head)
	if err != nil {
		return nil, err
	}
	who, err := s.actor(ctx, in.AgentName)
	if err != nil {
		return nil, err
	}
	now := s.now()
	id, err := core.NewID(now)
	if err != nil {
		return nil, err
	}
	rec, err := core.Open(id, now, who, core.Opened{
		Title: in.Title, Description: in.Description,
		SourceBranch: in.SourceBranch, TargetBranch: in.TargetBranch, Draft: in.Draft,
	}, core.Revision{Base: base, Head: head})
	if err != nil {
		return nil, err
	}
	if err := s.store.Append(ctx, core.KindPR, id, rec); err != nil {
		return nil, err
	}
	return s.GetPR(ctx, id)
}

// ListPRs returns all PRs, newest first. Filtering and search come later
// (R-ARCH-04).
func (s *Service) ListPRs(ctx context.Context, state string) ([]PRSummary, error) {
	ids, err := s.store.List(ctx, core.KindPR)
	if err != nil {
		return nil, err
	}
	out := []PRSummary{}
	for _, id := range ids {
		p, err := s.load(ctx, id)
		if err != nil {
			return nil, err
		}
		if state == "" || string(p.State) == state {
			out = append(out, summary(p))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

// GetPR returns one PR. id may be the full ID or any unique prefix or
// suffix of it; the last 8 characters (the random part) make a handy short ID.
func (s *Service) GetPR(ctx context.Context, id string) (*PR, error) {
	full, err := s.resolveID(ctx, id)
	if err != nil {
		return nil, err
	}
	p, err := s.load(ctx, full)
	if err != nil {
		return nil, err
	}
	out := detail(p)
	if out.Issues, err = s.linkedIssues(ctx, p.ID); err != nil {
		return nil, err
	}
	return out, nil
}

// UpdatePR records the source branch's current head as a new revision
// (R-PR-04). Earlier approvals no longer count (R-REV-03).
func (s *Service) UpdatePR(ctx context.Context, id, agent string) (*PR, error) {
	full, err := s.resolveID(ctx, id)
	if err != nil {
		return nil, err
	}
	p, err := s.load(ctx, full)
	if err != nil {
		return nil, err
	}
	head, err := s.repo.Resolve(ctx, p.SourceBranch)
	if err != nil {
		return nil, err
	}
	target, err := s.repo.Resolve(ctx, p.TargetBranch)
	if err != nil {
		return nil, err
	}
	base, err := s.repo.MergeBase(ctx, target, head)
	if err != nil {
		return nil, err
	}
	who, err := s.actor(ctx, agent)
	if err != nil {
		return nil, err
	}
	now := s.now()
	rid, err := core.NewID(now)
	if err != nil {
		return nil, err
	}
	rec, err := p.Revise(rid, now, who, base, head)
	if err != nil {
		return nil, err
	}
	if err := s.store.Append(ctx, core.KindPR, full, rec); err != nil {
		return nil, err
	}
	return s.GetPR(ctx, full)
}

// SubmitReview records a review of the PR's current revision.
func (s *Service) SubmitReview(ctx context.Context, in ReviewInput) (*PR, error) {
	full, err := s.resolveID(ctx, in.PR)
	if err != nil {
		return nil, err
	}
	p, err := s.load(ctx, full)
	if err != nil {
		return nil, err
	}
	// A review must be of what is on the branch now, not a stale revision.
	if head, err := s.repo.Resolve(ctx, p.SourceBranch); err == nil && head != p.Current().Head {
		return nil, fmt.Errorf("%w: %s moved since revision %d was recorded: record a new revision of %s first",
			core.ErrRule, p.SourceBranch, p.Current().Number, ShortID(full))
	}
	who, err := s.actor(ctx, in.AgentName)
	if err != nil {
		return nil, err
	}
	now := s.now()
	rid, err := core.NewID(now)
	if err != nil {
		return nil, err
	}
	rec, err := p.SubmitReview(rid, now, who, core.Verdict(in.Verdict), in.Body)
	if err != nil {
		return nil, err
	}
	if err := s.store.Append(ctx, core.KindPR, full, rec); err != nil {
		return nil, err
	}
	return s.GetPR(ctx, full)
}

func (s *Service) load(ctx context.Context, id string) (*core.PR, error) {
	recs, err := s.store.Records(ctx, core.KindPR, id)
	if err != nil {
		return nil, err
	}
	return core.Replay(recs)
}

func (s *Service) resolveID(ctx context.Context, prefix string) (string, error) {
	return s.resolve(ctx, core.KindPR, prefix)
}

// resolve finds the full ID of a PR or issue from the full ID or any
// unique prefix or suffix of it.
func (s *Service) resolve(ctx context.Context, kind core.Kind, prefix string) (string, error) {
	name := map[core.Kind]string{core.KindPR: "PR", core.KindIssue: "issue"}[kind]
	p := strings.ToUpper(strings.TrimPrefix(prefix, "#"))
	if p == "" {
		return "", fmt.Errorf("no %s id given: give the id or its last 8 characters", name)
	}
	ids, err := s.store.List(ctx, kind)
	if err != nil {
		return "", err
	}
	var match []string
	for _, id := range ids {
		if strings.HasPrefix(id, p) || strings.HasSuffix(id, p) {
			match = append(match, id)
		}
	}
	switch len(match) {
	case 0:
		return "", fmt.Errorf("%s %s: %w: list them to see their ids", name, prefix, core.ErrNotFound)
	case 1:
		return match[0], nil
	}
	return "", fmt.Errorf("%s id %q matches %d %ss: give more characters", name, prefix, len(match), name)
}

// ShortID is the last 8 characters of an ID, its random part.
func ShortID(id string) string { return id[len(id)-8:] }

func actor(a core.Actor) Actor { return Actor{Name: a.Name, Email: a.Email, Kind: string(a.Kind)} }

func summary(p *core.PR) PRSummary {
	return PRSummary{
		ID: p.ID, Title: p.Title, State: string(p.State), Author: actor(p.Author),
		SourceBranch: p.SourceBranch, TargetBranch: p.TargetBranch,
		Revision: p.Current().Number, Created: p.Created, Updated: p.Updated,
	}
}

func detail(p *core.PR) *PR {
	out := &PR{PRSummary: summary(p), Description: p.Description, Issues: []string{},
		Revisions: []Revision{}, Reviews: []Review{}, Timeline: []TimelineEvent{}}
	for _, r := range p.Revisions {
		out.Revisions = append(out.Revisions, Revision{Number: r.Number, Base: r.Base, Head: r.Head})
	}
	cur := p.Current().Number
	for _, r := range p.Reviews {
		out.Reviews = append(out.Reviews, Review{ID: r.ID, Reviewer: actor(r.Reviewer), Revision: r.Revision,
			Head: r.Head, Verdict: string(r.Verdict), Body: r.Body, Current: r.Revision == cur, At: r.At})
	}
	for _, r := range p.Records {
		ev := TimelineEvent{ID: r.ID, Type: string(r.Type), Actor: actor(r.Actor), At: r.At}
		switch r.Type {
		case core.RecordOpened:
			ev.Summary = fmt.Sprintf("opened %s -> %s at %s", r.Opened.SourceBranch, r.Opened.TargetBranch, r.Revision.Head[:12])
		case core.RecordRevised:
			ev.Summary = fmt.Sprintf("pushed revision %d (%s)", r.Revision.Number, r.Revision.Head[:12])
		case core.RecordReviewed:
			ev.Summary = fmt.Sprintf("%s on revision %d", r.Review.Verdict, r.Review.Revision)
		}
		out.Timeline = append(out.Timeline, ev)
	}
	return out
}
