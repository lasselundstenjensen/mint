package core

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// State is a PR state (R-PR-03).
type State string

const (
	StateDraft            State = "draft"
	StateOpen             State = "open"
	StateApproved         State = "approved"
	StateChangesRequested State = "changes-requested"
	StateMerged           State = "merged"
	StateClosed           State = "closed"
)

// PR is the state of a pull request derived from its records.
type PR struct {
	ID           string
	Title        string
	Description  string
	Author       Actor
	SourceBranch string
	TargetBranch string
	State        State
	Draft        bool
	Closed       bool
	Created      time.Time
	Updated      time.Time
	Revisions    []Revision
	Reviews      []ReviewEntry
	Checks       []CheckEntry // check results, in record order
	Landed       *Landing     // set once the PR has landed
	Records      []Record
	Policy       Policy // the policy State was derived under
}

// ReviewEntry is a review together with who gave it and when. Body and
// Retracted reflect later amendments (R-REV-04).
type ReviewEntry struct {
	Review
	ID         string
	Reviewer   Actor
	At         time.Time
	Retracted  bool
	Run        *AgentRun // the run of an agent that made it, if any
	Amendments []string  // IDs of review.amended records, oldest first
	Threads    []Thread  // one per line comment, in the same order
}

// Current returns the latest revision.
func (p *PR) Current() Revision { return p.Revisions[len(p.Revisions)-1] }

// SourceHead is the source branch head as last recorded: the head of the
// latest revision that is not a rebased one.
func (p *PR) SourceHead() string {
	for i := len(p.Revisions) - 1; i > 0; i-- {
		if p.Revisions[i].Rebased == "" {
			return p.Revisions[i].Head
		}
	}
	return p.Revisions[0].Head
}

// ErrRule is wrapped by every error that rejects an action under mint's rules.
var ErrRule = errors.New("rule violation")

func ruleErr(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrRule, fmt.Sprintf(format, a...))
}

// Replay builds a PR from its records and judges its reviews under pol.
// Records are applied in ID order, which is creation order, so every clone
// derives the same state.
func Replay(records []Record, pol Policy) (*PR, error) {
	if len(records) == 0 {
		return nil, errors.New("no records")
	}
	recs := append([]Record(nil), records...)
	sort.Slice(recs, func(i, j int) bool { return recs[i].ID < recs[j].ID })
	first := recs[0]
	if first.Type != RecordOpened || first.Opened == nil || first.Revision == nil {
		return nil, fmt.Errorf("pr %s: first record is %q, want %q", first.PR, first.Type, RecordOpened)
	}
	o := first.Opened
	p := &PR{
		ID: first.PR, Title: o.Title, Description: o.Description, Author: first.Actor,
		SourceBranch: o.SourceBranch, TargetBranch: o.TargetBranch, Draft: o.Draft,
		Created: first.At, Revisions: []Revision{*first.Revision}, Records: recs, Policy: pol,
	}
	for _, r := range recs[1:] {
		if r.Schema != Schema {
			return nil, fmt.Errorf("record %s: unsupported schema %d", r.ID, r.Schema)
		}
		switch r.Type {
		case RecordRevised:
			p.Revisions = append(p.Revisions, *r.Revision)
		case RecordReviewed:
			p.Reviews = append(p.Reviews, ReviewEntry{Review: *r.Review, ID: r.ID, Reviewer: r.Actor, Run: r.Run, At: r.At,
				Threads: make([]Thread, len(r.Review.Comments))})
		case RecordAmended:
			rv := p.review(r.Amend.Review)
			if rv == nil {
				return nil, fmt.Errorf("record %s amends unknown review %s", r.ID, r.Amend.Review)
			}
			rv.Amendments = append(rv.Amendments, r.ID)
			if r.Amend.Retracted {
				rv.Retracted = true
			} else {
				rv.Body = r.Amend.Body
			}
		case RecordReplied, RecordResolved, RecordThreadReopened:
			if err := p.applyThread(r); err != nil {
				return nil, err
			}
		case RecordLanded:
			p.Landed = r.Landing
		case RecordChecked:
			p.Checks = append(p.Checks, CheckEntry{Check: *r.Check, ID: r.ID, Actor: r.Actor, At: r.At})
		case RecordClosed:
			p.Closed = true
		case RecordReopened:
			p.Closed = false
		case RecordReady:
			p.Draft = false
		case RecordDrafted:
			p.Draft = true
		default:
			return nil, fmt.Errorf("record %s: unknown type %q", r.ID, r.Type)
		}
	}
	p.Updated = recs[len(recs)-1].At
	p.State = p.derive()
	return p, nil
}

// derive computes the state from the reviews of the current revision only, so
// a new revision drops earlier approvals (R-REV-03). Each reviewer's latest
// approve or request-changes counts. Any request for changes blocks; the PR
// is approved once it has the approvals its policy requires, and at least
// one (R-POL-02).
func (p *PR) derive() State {
	switch {
	case p.Landed != nil:
		return StateMerged
	case p.Closed:
		return StateClosed
	case p.Draft:
		return StateDraft
	}
	_, latest := p.latestVerdicts()
	approvals := 0
	for reviewer, v := range latest {
		if v == RequestChanges {
			return StateChangesRequested
		}
		if p.Policy.counts(reviewer) {
			approvals++
		}
	}
	if approvals > 0 && approvals >= p.Policy.RequiredApprovals && len(p.OpenEscalations()) == 0 {
		return StateApproved
	}
	return StateOpen
}

// latestVerdicts returns each reviewer's latest approve or request-changes
// on the current revision, leaving out retracted reviews, and the
// reviewers in the order they first gave one.
func (p *PR) latestVerdicts() ([]Actor, map[Actor]Verdict) {
	cur := p.Current().Number
	latest := map[Actor]Verdict{}
	var order []Actor
	for _, r := range p.Reviews {
		if r.Revision != cur || r.Retracted || (r.Verdict != Approve && r.Verdict != RequestChanges) {
			continue
		}
		if _, seen := latest[r.Reviewer]; !seen {
			order = append(order, r.Reviewer)
		}
		latest[r.Reviewer] = r.Verdict
	}
	return order, latest
}

// OpenEscalations returns the escalations not resolved yet. An escalation
// stays open, across revisions, until one of the humans it asked (any
// human when it asked none) approves the current revision after it was
// raised. Agent approvals never resolve it (R-REV-10).
func (p *PR) OpenEscalations() []ReviewEntry {
	cur := p.Current().Number
	var open []ReviewEntry
	for _, e := range p.Reviews {
		if e.Verdict != Escalate || e.Retracted {
			continue
		}
		resolved := false
		for _, r := range p.Reviews {
			resolved = resolved || (r.Revision == cur && r.Verdict == Approve && !r.Retracted &&
				r.At.After(e.At) && e.Escalation.asks(r.Reviewer))
		}
		if !resolved {
			open = append(open, e)
		}
	}
	return open
}

// NeedsHumanReview reports whether the PR waits for a person: it is not a
// draft, merged or closed, and no human approves the current revision or
// an escalation is still open.
func (p *PR) NeedsHumanReview() bool {
	if p.Draft || p.Terminal() {
		return false
	}
	human := slices.ContainsFunc(p.Approvers(), func(a Actor) bool { return a.Kind == Human })
	return !human || len(p.OpenEscalations()) > 0
}

func (p *PR) review(id string) *ReviewEntry {
	for i := range p.Reviews {
		if p.Reviews[i].ID == id {
			return &p.Reviews[i]
		}
	}
	return nil
}

// Terminal reports whether the PR accepts no more changes.
func (p *PR) Terminal() bool { return p.State == StateMerged || p.State == StateClosed }

// Open validates a new PR and returns its first record.
func Open(id string, at time.Time, author Actor, o Opened, rev Revision) (Record, error) {
	switch {
	case o.Title == "":
		return Record{}, ruleErr("a PR needs a title")
	case o.SourceBranch == "" || o.TargetBranch == "":
		return Record{}, ruleErr("a PR needs a source and a target branch")
	case o.SourceBranch == o.TargetBranch:
		return Record{}, ruleErr("source and target branch are both %q", o.SourceBranch)
	case rev.Head == rev.Base:
		return Record{}, ruleErr("%s has no commits that are not on %s", o.SourceBranch, o.TargetBranch)
	}
	if err := CheckSameRepo(o.Title + "\n" + o.Description); err != nil {
		return Record{}, err
	}
	rev.Number = 1
	return Record{Schema: Schema, ID: id, PR: id, Type: RecordOpened, At: at, Actor: author, Opened: &o, Revision: &rev}, nil
}

// Revise records a new head of the source branch (R-PR-04).
func (p *PR) Revise(id string, at time.Time, actor Actor, base, head string) (Record, error) {
	if p.Terminal() {
		return Record{}, ruleErr("PR %s is %s", p.ID, p.State)
	}
	if head == p.SourceHead() {
		return Record{}, ruleErr("%s has not moved since it was recorded (%s)", p.SourceBranch, short(head))
	}
	rev := Revision{Number: p.Current().Number + 1, Base: base, Head: head}
	return Record{Schema: Schema, ID: id, PR: p.ID, Type: RecordRevised, At: at, Actor: actor, Revision: &rev}, nil
}

// ReviseRebased records, as the next revision, the result of rebasing the
// current revision onto base when that changed the patch (R-MRG-06). ref
// is the mint ref that holds head.
func (p *PR) ReviseRebased(id string, at time.Time, actor Actor, base, head, ref string) (Record, error) {
	if p.Terminal() {
		return Record{}, ruleErr("PR %s is %s", p.ID, p.State)
	}
	rev := Revision{Number: p.Current().Number + 1, Base: base, Head: head, Rebased: ref}
	return Record{Schema: Schema, ID: id, PR: p.ID, Type: RecordRevised, At: at, Actor: actor, Revision: &rev}, nil
}

// SubmitReview validates a review of the current revision without
// anchored comments.
func (p *PR) SubmitReview(id string, at time.Time, reviewer Actor, v Verdict, body string) (Record, error) {
	return p.ReviewWithComments(id, at, reviewer, v, body, nil, nil)
}

// ReviewWithComments validates a review of the current revision with
// comments anchored to it. diff is the current revision's diff (base to
// head); every comment must point to lines inside it (R-REV-02).
func (p *PR) ReviewWithComments(id string, at time.Time, reviewer Actor, v Verdict, body string, comments []LineComment, diff []FileDiff) (Record, error) {
	switch v {
	case Approve, RequestChanges, Comment:
	case Escalate:
		return Record{}, ruleErr("an escalation needs a trigger, a question and an assessment (R-REV-09)")
	default:
		return Record{}, ruleErr("unknown verdict %q", v)
	}
	if p.Terminal() {
		return Record{}, ruleErr("PR %s is %s", p.ID, p.State)
	}
	if p.Draft && v == Approve {
		return Record{}, ruleErr("PR %s is a draft and cannot be approved", p.ID)
	}
	if v == Approve && reviewer.Email == p.Author.Email && !p.Policy.AllowSelfApproval {
		return Record{}, ruleErr("authors cannot approve their own PR")
	}
	if v == RequestChanges && body == "" && len(comments) == 0 {
		return Record{}, ruleErr("a %s review needs a body", v)
	}
	if err := CheckSameRepo(body); err != nil {
		return Record{}, err
	}
	for _, c := range comments {
		if err := checkComment(c, diff); err != nil {
			return Record{}, err
		}
	}
	cur := p.Current()
	rev := Review{Revision: cur.Number, Head: cur.Head, Verdict: v, Body: body, Comments: comments}
	return Record{Schema: Schema, ID: id, PR: p.ID, Type: RecordReviewed, At: at, Actor: reviewer, Review: &rev}, nil
}

func checkComment(c LineComment, diff []FileDiff) error {
	switch {
	case strings.TrimSpace(c.Body) == "":
		return ruleErr("a comment on %s needs a body", c.Path)
	case c.StartLine < 1 || c.EndLine < c.StartLine:
		return ruleErr("comment on %s: lines %d-%d are not a valid range", c.Path, c.StartLine, c.EndLine)
	}
	if err := CheckSameRepo(c.Body); err != nil {
		return err
	}
	for _, f := range diff {
		if f.NewPath == c.Path {
			if f.Commentable(c.StartLine, c.EndLine) {
				return nil
			}
			return ruleErr("comment on %s: lines %d-%d are not in this revision's diff; comment on changed lines or their context", c.Path, c.StartLine, c.EndLine)
		}
	}
	return ruleErr("comment on %s: the file is not changed in this revision; comment on a changed file", c.Path)
}

// AmendReview changes the body of, or retracts, an earlier review. Only its
// reviewer may do so (R-REV-04).
func (p *PR) AmendReview(id string, at time.Time, actor Actor, review string, body string, retract bool) (Record, error) {
	rv := p.review(review)
	switch {
	case rv == nil:
		return Record{}, fmt.Errorf("review %s of PR %s: %w", review, p.ID, ErrNotFound)
	case rv.Reviewer != actor:
		return Record{}, ruleErr("only %s can amend their review", rv.Reviewer.Name)
	case rv.Retracted:
		return Record{}, ruleErr("review %s is already retracted", review)
	case p.Terminal():
		return Record{}, ruleErr("PR %s is %s", p.ID, p.State)
	case !retract && body == rv.Body:
		return Record{}, ruleErr("the review already has this body")
	case !retract && body == "" && (rv.Verdict == RequestChanges || rv.Verdict == Escalate):
		return Record{}, ruleErr("a %s review needs a body: retract it instead", rv.Verdict)
	}
	if err := CheckSameRepo(body); err != nil {
		return Record{}, err
	}
	a := &Amend{Review: review, Retracted: retract}
	if !retract {
		a.Body = body
	}
	return Record{Schema: Schema, ID: id, PR: p.ID, Type: RecordAmended, At: at, Actor: actor, Amend: a}, nil
}

// Action is a change of PR state that is not a review or a revision.
type Action string

const (
	ActionClose  Action = "close"
	ActionReopen Action = "reopen"
	ActionReady  Action = "ready" // draft to ready for review
	ActionDraft  Action = "draft" // back to draft
)

// Transitions lists, for each state, the actions allowed in it (R-PR-03).
// Approve, request-changes and new revisions move between open, approved
// and changes-requested; merged is reached only by landing (M5).
var Transitions = map[State][]Action{
	StateDraft:            {ActionReady, ActionClose},
	StateOpen:             {ActionDraft, ActionClose},
	StateApproved:         {ActionDraft, ActionClose},
	StateChangesRequested: {ActionDraft, ActionClose},
	StateClosed:           {ActionReopen},
	StateMerged:           {},
}

// Act validates a state change and returns its record.
func (p *PR) Act(id string, at time.Time, actor Actor, a Action) (Record, error) {
	types := map[Action]RecordType{ActionClose: RecordClosed, ActionReopen: RecordReopened, ActionReady: RecordReady, ActionDraft: RecordDrafted}
	t, known := types[a]
	if !known {
		return Record{}, ruleErr("unknown action %q: use close, reopen, ready or draft", a)
	}
	allowed := false
	for _, x := range Transitions[p.State] {
		allowed = allowed || x == a
	}
	if !allowed {
		return Record{}, ruleErr("cannot %s PR %s: it is %s", a, p.ID, p.State)
	}
	return Record{Schema: Schema, ID: id, PR: p.ID, Type: t, At: at, Actor: actor}, nil
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}
