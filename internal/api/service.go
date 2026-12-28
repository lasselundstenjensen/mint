package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/lasselundstenjensen/mint/internal/config"
	"github.com/lasselundstenjensen/mint/internal/core"
	"github.com/rs/zerolog"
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

// append stores rec on the issue or PR id and logs it (R-CLI-10).
func (s *Service) append(ctx context.Context, kind core.Kind, id string, rec core.Record) error {
	if rec.Actor.Kind == core.Agent {
		rec.Run = agentRun(ctx)
	}
	if err := s.store.Append(ctx, kind, id, rec); err != nil {
		return err
	}
	zerolog.Ctx(ctx).Info().Str("kind", string(kind)).Str("id", id).Str("type", string(rec.Type)).Str("by", rec.Actor.Name).Msg("record appended")
	return nil
}

type agentRunKey struct{}

// withAgentRun marks what follows as the work of one run of an agent. Every
// record that an agent makes with this context names the run (R-AGT-03), and
// so does every line in mint's log.
func withAgentRun(ctx context.Context, run core.AgentRun) context.Context {
	ctx = zerolog.Ctx(ctx).With().Str("run", run.ID).Logger().WithContext(ctx)
	return context.WithValue(ctx, agentRunKey{}, &run)
}

// agentRun is the run that ctx belongs to, nil if there is none.
func agentRun(ctx context.Context) *core.AgentRun {
	run, _ := ctx.Value(agentRunKey{}).(*core.AgentRun)
	return run
}

// runOf is a run as the API shows it, nil if there was none.
func runOf(r *core.AgentRun) *AgentRun {
	if r == nil {
		return nil
	}
	return &AgentRun{ID: r.ID, Version: r.Version, Model: r.Model, Config: r.Config, Issue: r.Issue, StartedBy: actor(r.StartedBy)}
}

// actor is who does something: the named agent, or without a name the
// human whose git identity is set here.
func (s *Service) actor(ctx context.Context, agent string) (core.Actor, error) {
	if agent != "" {
		return core.NewAgent(agent)
	}
	name, email, err := s.repo.Identity(ctx)
	if err != nil {
		return core.Actor{}, err
	}
	return core.NewHuman(name, email)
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
	base, head, err := s.baseAndHead(ctx, in.SourceBranch, in.TargetBranch)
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
	closes, err := s.closedIssues(ctx, in.Description)
	if err != nil {
		return nil, err
	}
	if err := s.append(ctx, core.KindPR, id, rec); err != nil {
		return nil, err
	}
	for _, issue := range closes {
		if _, err := s.LinkIssue(ctx, issue, id, in.AgentName); err != nil {
			return nil, err
		}
	}
	return s.GetPR(ctx, id)
}

// baseAndHead returns the merge base of two branches and the source's
// head. Branches that are missing or unrelated break a rule: the caller
// named them.
func (s *Service) baseAndHead(ctx context.Context, source, target string) (base, head string, err error) {
	head, err = s.repo.Resolve(ctx, source)
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrRule, err)
	}
	tip, err := s.repo.Resolve(ctx, target)
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrRule, err)
	}
	base, err = s.repo.MergeBase(ctx, tip, head)
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrRule, err)
	}
	return base, head, nil
}

// closedIssues resolves the "Closes <issue>" references in a PR
// description to issue IDs, or fails if one names no issue (R-ISS-03).
func (s *Service) closedIssues(ctx context.Context, description string) ([]string, error) {
	var out []string
	for _, ref := range core.ClosingRefs(description) {
		id, err := s.resolve(ctx, core.KindIssue, ref)
		if err != nil {
			return nil, fmt.Errorf("closes %s: %w", ref, err)
		}
		out = append(out, id)
	}
	return out, nil
}

// ListPRs returns all PRs, newest first. Filtering and search come later
// (R-ARCH-04).
func (s *Service) ListPRs(ctx context.Context, state string) ([]PRSummary, error) {
	all, err := s.store.RecordsOfAll(ctx, core.KindPR)
	if err != nil {
		return nil, err
	}
	policies := map[string]config.Policy{} // by target branch
	out := []PRSummary{}
	for _, recs := range all {
		p, err := s.replay(ctx, recs, policies)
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
	out.Closes = []string{}
	for _, ref := range core.ClosingRefs(p.Description) {
		out.Closes = append(out.Closes, matching(out.Issues, ref)...)
	}
	if err := s.placeComments(ctx, p, out); err != nil {
		return nil, err
	}
	if out.CriticalAreas, err = s.criticalAreas(ctx, p); err != nil {
		return nil, err
	}
	return out, nil
}

// criticalAreas lists the critical areas the PR's current revision
// touches, under the policy of its target branch. A rename touches both
// its old and its new path.
func (s *Service) criticalAreas(ctx context.Context, p *core.PR) ([]CriticalArea, error) {
	pol, err := s.policyAt(ctx, p.TargetBranch)
	if err != nil {
		return nil, err
	}
	cur := p.Current()
	changes, err := s.repo.DiffFiles(ctx, cur.Base, cur.Head)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, c := range changes {
		if c.OldPath != "" {
			paths = append(paths, c.OldPath)
		}
		paths = append(paths, c.Path)
	}
	out := []CriticalArea{}
	for _, a := range pol.Touched(paths) {
		out = append(out, CriticalArea{Name: a.Name, Paths: a.Paths, Owners: append([]string{}, a.Owners...)})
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
	base, head, err := s.baseAndHead(ctx, p.SourceBranch, p.TargetBranch)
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
	if err := s.append(ctx, core.KindPR, full, rec); err != nil {
		return nil, err
	}
	return s.GetPR(ctx, full)
}

// SubmitReview records a review of the PR's current revision. It refuses
// one written for an earlier revision (ReviewInput.Revision).
func (s *Service) SubmitReview(ctx context.Context, in ReviewInput) (*PR, error) {
	full, err := s.resolveID(ctx, in.PR)
	if err != nil {
		return nil, err
	}
	p, err := s.load(ctx, full)
	if err != nil {
		return nil, err
	}
	if cur := p.Current().Number; in.Revision != 0 && in.Revision != cur {
		return nil, fmt.Errorf("%w: %s is now at revision %d: look at what changed since revision %d, then review again",
			ErrRule, ShortID(full), cur, in.Revision)
	}
	// A review must be of what is on the branch now, not a stale revision.
	if head, err := s.repo.Resolve(ctx, p.SourceBranch); err == nil && head != p.SourceHead() {
		return nil, fmt.Errorf("%w: %s moved since it was recorded: record a new revision of %s first",
			core.ErrRule, p.SourceBranch, ShortID(full))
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
	var comments []core.LineComment
	var diff []core.FileDiff
	if len(in.Comments) > 0 {
		cur := p.Current()
		patch, err := s.repo.Diff(ctx, cur.Base, cur.Head, diffContext)
		if err != nil {
			return nil, err
		}
		if diff, err = core.ParseDiff(patch); err != nil {
			return nil, err
		}
		for _, c := range in.Comments {
			end := c.EndLine
			if end == 0 {
				end = c.StartLine
			}
			comments = append(comments, core.LineComment{Path: c.Path, StartLine: c.StartLine, EndLine: end, Body: c.Body})
		}
	}
	var rec core.Record
	switch {
	case in.Escalation != nil && in.Verdict != string(core.Escalate):
		return nil, fmt.Errorf("%w: only an escalate review carries an escalation", ErrRule)
	case in.Escalation != nil && (in.Body != "" || len(in.Comments) > 0):
		return nil, fmt.Errorf("%w: an escalate review says everything in its question and assessment: leave out the body and line comments", ErrRule)
	case in.Escalation != nil:
		esc, err := s.escalation(ctx, p, *in.Escalation)
		if err != nil {
			return nil, err
		}
		rec, err = p.Escalate(rid, now, who, esc)
		if err != nil {
			return nil, err
		}
	default:
		if rec, err = p.ReviewWithComments(rid, now, who, core.Verdict(in.Verdict), in.Body, comments, diff); err != nil {
			return nil, err
		}
	}
	if err := s.append(ctx, core.KindPR, full, rec); err != nil {
		return nil, err
	}
	return s.GetPR(ctx, full)
}

// RecordCheck records the result of a check run on the PR's current
// revision by any runner (R-CHK-01, R-CHK-02).
func (s *Service) RecordCheck(ctx context.Context, in CheckInput) (*PR, error) {
	full, err := s.resolveID(ctx, in.PR)
	if err != nil {
		return nil, err
	}
	p, err := s.load(ctx, full)
	if err != nil {
		return nil, err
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
	rec, err := p.RecordCheck(rid, now, who, core.Check{Name: in.Name, Status: core.CheckStatus(in.Status), Head: in.Head, Log: in.Log})
	if err != nil {
		return nil, err
	}
	if err := s.append(ctx, core.KindPR, full, rec); err != nil {
		return nil, err
	}
	return s.GetPR(ctx, full)
}

// escalation turns the input into a core escalation. A critical-area
// escalation that names no owners asks the owners of the touched area
// named by Rule, or of every touched area when Rule is empty (R-REV-11).
func (s *Service) escalation(ctx context.Context, p *core.PR, in EscalationInput) (core.Escalation, error) {
	e := core.Escalation{Trigger: core.Trigger(in.Trigger), Rule: in.Rule, Question: in.Question,
		Assessment: in.Assessment, Owners: in.Owners}
	if e.Trigger != core.TriggerCriticalArea || len(e.Owners) > 0 {
		return e, nil
	}
	areas, err := s.criticalAreas(ctx, p)
	if err != nil {
		return core.Escalation{}, err
	}
	var names []string
	for _, a := range areas {
		if in.Rule == "" || a.Name == in.Rule {
			names = append(names, a.Name)
			e.Owners = appendNew(e.Owners, a.Owners...)
		}
	}
	if e.Rule == "" {
		e.Rule = strings.Join(names, ", ")
	}
	return e, nil
}

// appendNew appends the items not in list yet.
func appendNew(list []string, items ...string) []string {
	for _, it := range items {
		if !slices.Contains(list, it) {
			list = append(list, it)
		}
	}
	return list
}

func (s *Service) load(ctx context.Context, id string) (*core.PR, error) {
	recs, err := s.store.Records(ctx, core.KindPR, id)
	if err != nil {
		return nil, err
	}
	return s.replay(ctx, recs, map[string]config.Policy{})
}

// replay derives a PR from its records. A PR is judged under the policy
// of the branch it targets, never the policy it proposes (R-POL-03); the
// target is fixed when the PR opens. policies caches policies by branch.
func (s *Service) replay(ctx context.Context, recs []core.Record, policies map[string]config.Policy) (*core.PR, error) {
	target := targetBranch(recs)
	pol, ok := policies[target]
	if !ok {
		var err error
		if pol, err = s.policyAt(ctx, target); err != nil {
			return nil, err
		}
		policies[target] = pol
	}
	return core.Replay(recs, corePolicy(pol))
}

// targetBranch returns the branch named in a PR's opened record.
func targetBranch(recs []core.Record) string {
	for _, r := range recs {
		if r.Type == core.RecordOpened && r.Opened != nil {
			return r.Opened.TargetBranch
		}
	}
	return ""
}

// policyAt reads the committed policy file at a branch's tip.
func (s *Service) policyAt(ctx context.Context, branch string) (config.Policy, error) {
	data, err := s.repo.ReadFile(ctx, branch, config.Dir+"/"+config.PolicyFile)
	if errors.Is(err, core.ErrNotFound) {
		return config.ParsePolicy(nil)
	}
	if err != nil {
		return config.Policy{}, err
	}
	return config.ParsePolicy(data)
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
		return "", fmt.Errorf("%w: no %s id given: give the id or its last 8 characters", ErrRule, name)
	}
	ids, err := s.store.List(ctx, kind)
	if err != nil {
		return "", err
	}
	match := matching(ids, p)
	switch len(match) {
	case 0:
		return "", fmt.Errorf("%s %s: %w: list them to see their ids", name, prefix, core.ErrNotFound)
	case 1:
		return match[0], nil
	}
	return "", fmt.Errorf("%w: %s id %q matches %d %ss: give more characters", ErrRule, name, prefix, len(match), name)
}

// ShortID is the last 8 characters of an ID, its random part.
func ShortID(id string) string { return id[len(id)-8:] }

func actor(a core.Actor) Actor { return Actor{Name: a.Name, Email: a.Email, Kind: string(a.Kind)} }

func summary(p *core.PR) PRSummary {
	return PRSummary{
		ID: p.ID, Title: p.Title, State: string(p.State), Author: actor(p.Author),
		SourceBranch: p.SourceBranch, TargetBranch: p.TargetBranch,
		Revision: p.Current().Number, Created: p.Created, Updated: p.Updated,
		NeedsHumanReview: p.NeedsHumanReview(),
	}
}

func detail(p *core.PR) *PR {
	out := &PR{PRSummary: summary(p), Description: p.Description, Issues: []string{},
		Revisions: []Revision{}, Reviews: []Review{}, Timeline: []TimelineEvent{}, OpenEscalations: []string{}}
	for _, e := range p.OpenEscalations() {
		out.OpenEscalations = append(out.OpenEscalations, e.ID)
	}
	if l := p.Landed; l != nil {
		out.Landing = &Landing{Strategy: string(l.Strategy), Revision: l.Revision, Target: l.Target, From: l.From, To: l.To,
			Commits: append([]string{}, l.Commits...), Approvers: append([]string{}, l.Approvers...), Checks: append([]string{}, l.Checks...)}
	}
	out.Checks = []CheckResult{}
	for _, c := range p.CurrentChecks() {
		out.Checks = append(out.Checks, CheckResult{ID: c.ID, Name: c.Name, Status: string(c.Status), Revision: c.Revision,
			Head: c.Head, Log: c.Log, Actor: actor(c.Actor), At: c.At})
	}
	sort.Slice(out.Checks, func(i, j int) bool { return out.Checks[i].Name < out.Checks[j].Name })
	for _, r := range p.Revisions {
		out.Revisions = append(out.Revisions, Revision{Number: r.Number, Base: r.Base, Head: r.Head, Rebased: r.Rebased})
	}
	cur := p.Current().Number
	for _, r := range p.Reviews {
		rv := Review{ID: r.ID, Reviewer: actor(r.Reviewer), Run: runOf(r.Run), Revision: r.Revision,
			Head: r.Head, Verdict: string(r.Verdict), Body: r.Body, Current: r.Revision == cur, At: r.At,
			Retracted: r.Retracted, Amendments: append([]string{}, r.Amendments...), Comments: []ReviewComment{}}
		for i, c := range r.Comments {
			rc := ReviewComment{Path: c.Path, StartLine: c.StartLine, EndLine: c.EndLine,
				Body: c.Body, Commit: r.Head, Revision: r.Revision, Number: i + 1, Replies: []Reply{}}
			for _, a := range r.Threads[i].Replies {
				rc.Replies = append(rc.Replies, Reply{ID: a.ID, Author: actor(a.Author), Body: a.Body, At: a.At})
			}
			if by := r.Threads[i].ResolvedBy; by != nil {
				who := actor(*by)
				rc.ResolvedBy = &who
			}
			rv.Comments = append(rv.Comments, rc)
		}
		if e := r.Escalation; e != nil {
			rv.Escalation = &Escalation{Trigger: string(e.Trigger), Rule: e.Rule, Question: e.Question,
				Assessment: e.Assessment, Owners: append([]string{}, e.Owners...)}
		}
		out.Reviews = append(out.Reviews, rv)
	}
	for _, r := range p.Records {
		ev := TimelineEvent{ID: r.ID, Type: string(r.Type), Actor: actor(r.Actor), At: r.At, Run: runOf(r.Run)}
		switch r.Type {
		case core.RecordOpened:
			ev.Summary = fmt.Sprintf("opened %s -> %s at %s", r.Opened.SourceBranch, r.Opened.TargetBranch, r.Revision.Head[:12])
		case core.RecordRevised:
			ev.Summary = fmt.Sprintf("pushed revision %d (%s)", r.Revision.Number, r.Revision.Head[:12])
			if r.Revision.Rebased != "" {
				ev.Summary = fmt.Sprintf("rebasing changed the patch: revision %d (%s) on %s", r.Revision.Number, r.Revision.Head[:12], r.Revision.Rebased)
			}
		case core.RecordReviewed:
			ev.Summary = fmt.Sprintf("%s on revision %d", r.Review.Verdict, r.Review.Revision)
			if n := len(r.Review.Comments); n > 0 {
				ev.Summary += fmt.Sprintf(" with %d line comment(s)", n)
			}
		case core.RecordAmended:
			if r.Amend.Retracted {
				ev.Summary = "retracted review " + r.Amend.Review
			} else {
				ev.Summary = "edited review " + r.Amend.Review
			}
		case core.RecordReplied:
			ev.Summary = fmt.Sprintf("replied to line comment %d of review %s", r.Thread.Comment, r.Thread.Review)
		case core.RecordResolved:
			ev.Summary = fmt.Sprintf("resolved line comment %d of review %s", r.Thread.Comment, r.Thread.Review)
		case core.RecordThreadReopened:
			ev.Summary = fmt.Sprintf("reopened line comment %d of review %s", r.Thread.Comment, r.Thread.Review)
		case core.RecordClosed:
			ev.Summary = "closed the PR"
		case core.RecordReopened:
			ev.Summary = "reopened the PR"
		case core.RecordReady:
			ev.Summary = "marked the PR ready for review"
		case core.RecordDrafted:
			ev.Summary = "converted the PR to a draft"
		case core.RecordChecked:
			ev.Summary = fmt.Sprintf("check %s: %s on revision %d", r.Check.Name, r.Check.Status, r.Check.Revision)
		case core.RecordLanded:
			ev.Summary = fmt.Sprintf("landed revision %d on %s (%s, %d commits)", r.Landing.Revision, r.Landing.Target, r.Landing.Strategy, len(r.Landing.Commits))
		}
		out.Timeline = append(out.Timeline, ev)
	}
	return out
}

// corePolicy is the part of the policy the core needs to judge reviews.
func corePolicy(p config.Policy) core.Policy {
	return core.Policy{
		RequiredApprovals:   p.RequiredApprovals,
		AgentApprovalsCount: p.AgentApprovalsCount,
		AllowSelfApproval:   p.AllowSelfApproval,
		RequiredChecks:      p.RequiredChecks,
	}
}

// matching returns the IDs that start or end with ref.
func matching(ids []string, ref string) []string {
	var out []string
	for _, id := range ids {
		if strings.HasPrefix(id, ref) || strings.HasSuffix(id, ref) {
			out = append(out, id)
		}
	}
	return out
}
