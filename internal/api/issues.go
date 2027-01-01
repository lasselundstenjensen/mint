package api

import (
	"context"
	"fmt"
	"sort"

	"github.com/lasselundstenjensen/mint/internal/config"
	"github.com/lasselundstenjensen/mint/internal/core"
	"github.com/rs/zerolog"
)

// AddIssue creates an issue with no labels (R-CLI-06).
func (s *Service) AddIssue(ctx context.Context, in AddIssueInput) (*Issue, error) {
	who, err := s.actor(ctx, in.AgentName)
	if err != nil {
		return nil, err
	}
	now := s.now()
	id, err := core.NewID(now)
	if err != nil {
		return nil, err
	}
	rec, err := core.OpenIssue(id, now, who, in.Title, in.Body)
	if err != nil {
		return nil, err
	}
	if err := s.append(ctx, core.KindIssue, id, rec); err != nil {
		return nil, err
	}
	return s.GetIssue(ctx, id)
}

// ListIssues returns the issues that match f, oldest first.
func (s *Service) ListIssues(ctx context.Context, f IssueFilter) ([]IssueSummary, error) {
	issues, err := s.issues(ctx)
	if err != nil {
		return nil, err
	}
	out := []IssueSummary{}
	for _, is := range issues {
		if (f.State == "" || string(is.State) == f.State) && (f.Label == "" || is.HasLabel(f.Label)) {
			out = append(out, issueSummary(is))
		}
	}
	return out, nil
}

// GetIssue returns one issue. id may be any unique prefix or suffix.
func (s *Service) GetIssue(ctx context.Context, id string) (*Issue, error) {
	is, err := s.loadIssue(ctx, id)
	if err != nil {
		return nil, err
	}
	return issueDetail(is), nil
}

// LabelOptions lists the labels of .mint/labels.yaml (R-ISS-05, R-ISS-06).
func (s *Service) LabelOptions() []LabelOption {
	out := []LabelOption{}
	for _, l := range s.config.Labels.Labels {
		out = append(out, LabelOption{Name: l.Name, Description: l.Description, BuiltIn: l.Name == config.FactoryLabel})
	}
	return out
}

// LabelView lists every open issue with its labels, and the label options
// (R-CLI-07).
func (s *Service) LabelView(ctx context.Context) (*LabelView, error) {
	issues, err := s.ListIssues(ctx, IssueFilter{State: string(core.IssueOpen)})
	if err != nil {
		return nil, err
	}
	v := &LabelView{Issues: issues, Options: s.LabelOptions()}
	zerolog.Ctx(ctx).Info().Int("issues", len(v.Issues)).Int("options", len(v.Options)).Msg("labels listed")
	return v, nil
}

// SetLabel adds or removes one label (R-CLI-07). Only labels in
// .mint/labels.yaml can be added (R-ISS-05).
func (s *Service) SetLabel(ctx context.Context, issue, label string, add bool, agent string) (*Issue, error) {
	return s.changeIssue(ctx, issue, agent, func(is *core.Issue, id string, who core.Actor) (core.Record, error) {
		return is.SetLabel(id, s.now(), who, label, add, s.config.Labels.Has)
	})
}

// SetAssignee adds or removes an assignee, named by email.
func (s *Service) SetAssignee(ctx context.Context, issue, email string, add bool, agent string) (*Issue, error) {
	return s.changeIssue(ctx, issue, agent, func(is *core.Issue, id string, who core.Actor) (core.Record, error) {
		return is.SetAssignee(id, s.now(), who, email, add)
	})
}

// EditIssue replaces the title and body.
func (s *Service) EditIssue(ctx context.Context, issue, title, body, agent string) (*Issue, error) {
	return s.changeIssue(ctx, issue, agent, func(is *core.Issue, id string, who core.Actor) (core.Record, error) {
		return is.Edit(id, s.now(), who, title, body)
	})
}

// CommentIssue adds a comment.
func (s *Service) CommentIssue(ctx context.Context, issue, body, agent string) (*Issue, error) {
	return s.changeIssue(ctx, issue, agent, func(is *core.Issue, id string, who core.Actor) (core.Record, error) {
		return is.AddComment(id, s.now(), who, body)
	})
}

// SetIssueState closes or reopens an issue (state "closed" or "open").
func (s *Service) SetIssueState(ctx context.Context, issue, state, agent string) (*Issue, error) {
	return s.changeIssue(ctx, issue, agent, func(is *core.Issue, id string, who core.Actor) (core.Record, error) {
		return is.SetState(id, s.now(), who, core.IssueState(state))
	})
}

// LinkIssue links an issue and a PR (R-ISS-03). The link shows on both.
func (s *Service) LinkIssue(ctx context.Context, issue, pr, agent string) (*Issue, error) {
	if err := core.CheckSameRepo(pr); err != nil {
		return nil, err
	}
	full, err := s.resolveID(ctx, pr)
	if err != nil {
		return nil, err
	}
	return s.changeIssue(ctx, issue, agent, func(is *core.Issue, id string, who core.Actor) (core.Record, error) {
		return is.LinkPR(id, s.now(), who, full)
	})
}

func (s *Service) changeIssue(ctx context.Context, issue, agent string,
	change func(is *core.Issue, id string, who core.Actor) (core.Record, error)) (*Issue, error) {
	is, err := s.loadIssue(ctx, issue)
	if err != nil {
		return nil, err
	}
	who, err := s.actor(ctx, agent)
	if err != nil {
		return nil, err
	}
	id, err := core.NewID(s.now())
	if err != nil {
		return nil, err
	}
	rec, err := change(is, id, who)
	if err != nil {
		return nil, err
	}
	if err := s.append(ctx, core.KindIssue, is.ID, rec); err != nil {
		return nil, err
	}
	return s.GetIssue(ctx, is.ID)
}

// Status counts issues and PRs (R-CLI-08).
func (s *Service) Status(ctx context.Context) (*Status, error) {
	issues, err := s.issues(ctx)
	if err != nil {
		return nil, err
	}
	prIDs, err := s.store.List(ctx, core.KindPR)
	if err != nil {
		return nil, err
	}
	st := &Status{Factory: Factory{Issues: []string{}}}
	if locker, ok := s.store.(core.RunLocker); ok {
		running, issue, err := locker.Running(ctx)
		if err != nil {
			return nil, err
		}
		if st.Factory.Running = running; issue != "" {
			st.Factory.Issues = append(st.Factory.Issues, issue)
		}
	}
	active := map[string]bool{}
	for _, id := range prIDs {
		p, err := s.load(ctx, id)
		if err != nil {
			return nil, err
		}
		switch {
		case p.State == core.StateMerged:
			st.PRs.Merged++
			continue
		case p.State == core.StateClosed:
			continue
		}
		active[p.ID] = true
		st.PRs.Open++
		if p.NeedsHumanReview() {
			st.PRs.AwaitingHumanReview++
		}
	}
	for _, is := range issues {
		switch {
		case is.State == core.IssueClosed:
			st.Issues.Done++
		case anyActive(is.Links, active):
			st.Issues.InProgress++
		default:
			st.Issues.Open++
		}
	}
	zerolog.Ctx(ctx).Info().Int("issues", len(issues)).Int("prs", len(prIDs)).Msg("status counted")
	return st, nil
}

func anyActive(prs []string, active map[string]bool) bool {
	for _, id := range prs {
		if active[id] {
			return true
		}
	}
	return false
}

func (s *Service) issues(ctx context.Context) ([]*core.Issue, error) {
	all, err := s.store.RecordsOfAll(ctx, core.KindIssue)
	if err != nil {
		return nil, err
	}
	var out []*core.Issue
	for _, recs := range all {
		is, err := core.ReplayIssue(recs)
		if err != nil {
			return nil, err
		}
		out = append(out, is)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (s *Service) loadIssue(ctx context.Context, id string) (*core.Issue, error) {
	full, err := s.resolve(ctx, core.KindIssue, id)
	if err != nil {
		return nil, err
	}
	recs, err := s.store.Records(ctx, core.KindIssue, full)
	if err != nil {
		return nil, err
	}
	return core.ReplayIssue(recs)
}

// linkedIssues returns the IDs of issues linked to a PR.
func (s *Service) linkedIssues(ctx context.Context, pr string) ([]string, error) {
	issues, err := s.issues(ctx)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, is := range issues {
		for _, l := range is.Links {
			if l == pr {
				out = append(out, is.ID)
			}
		}
	}
	return out, nil
}

func issueSummary(is *core.Issue) IssueSummary {
	out := IssueSummary{ID: is.ID, Title: is.Title, State: string(is.State), Author: actor(is.Author),
		Labels: append([]string{}, is.Labels...), Assignees: append([]string{}, is.Assignees...),
		Links: append([]string{}, is.Links...), Created: is.Created, Updated: is.Updated}
	if q := is.OpenQuestion(); q != nil && is.State == core.IssueOpen {
		out.Question = &Comment{ID: q.ID, Author: actor(q.Actor), At: q.At, Body: q.Comment}
	}
	return out
}

func issueDetail(is *core.Issue) *Issue {
	out := &Issue{IssueSummary: issueSummary(is), Body: is.Body, Comments: []Comment{}, Timeline: []TimelineEvent{}}
	for _, c := range is.Comments {
		out.Comments = append(out.Comments, Comment{ID: c.ID, Author: actor(c.Author), At: c.At, Body: c.Body})
	}
	for _, r := range is.Records {
		ev := TimelineEvent{ID: r.ID, Type: string(r.Type), Actor: actor(r.Actor), At: r.At, Run: runOf(r.Run)}
		switch r.Type {
		case core.RecordIssueOpened:
			ev.Summary = "opened the issue"
		case core.RecordIssueEdited:
			ev.Summary = fmt.Sprintf("edited the issue, title %q", r.Edit.Title)
		case core.RecordIssueLabelled:
			ev.Summary = "added label " + r.Label
		case core.RecordIssueUnlabelled:
			ev.Summary = "removed label " + r.Label
		case core.RecordIssueAssigned:
			ev.Summary = "assigned " + r.Assignee
		case core.RecordIssueUnassigned:
			ev.Summary = "unassigned " + r.Assignee
		case core.RecordIssueCommented:
			ev.Summary = "commented"
		case core.RecordIssueClosed:
			ev.Summary = "closed the issue"
		case core.RecordIssueReopened:
			ev.Summary = "reopened the issue"
		case core.RecordIssueLinked:
			ev.Summary = "linked PR " + r.Link
		}
		out.Timeline = append(out.Timeline, ev)
	}
	return out
}
