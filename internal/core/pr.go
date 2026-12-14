package core

import (
	"errors"
	"fmt"
	"sort"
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
	Created      time.Time
	Updated      time.Time
	Revisions    []Revision
	Reviews      []ReviewEntry
	Records      []Record
}

// ReviewEntry is a review together with who gave it and when.
type ReviewEntry struct {
	Review
	ID       string
	Reviewer Actor
	At       time.Time
}

// Current returns the latest revision.
func (p *PR) Current() Revision { return p.Revisions[len(p.Revisions)-1] }

// ErrRule is wrapped by every error that rejects an action under mint's rules.
var ErrRule = errors.New("rule violation")

func ruleErr(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrRule, fmt.Sprintf(format, a...))
}

// Replay builds a PR from its records. Records are applied in ID order, which
// is creation order, so every clone derives the same state.
func Replay(records []Record) (*PR, error) {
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
		Created: first.At, Revisions: []Revision{*first.Revision}, Records: recs,
	}
	for _, r := range recs[1:] {
		if r.Schema != Schema {
			return nil, fmt.Errorf("record %s: unsupported schema %d", r.ID, r.Schema)
		}
		switch r.Type {
		case RecordRevised:
			p.Revisions = append(p.Revisions, *r.Revision)
		case RecordReviewed:
			p.Reviews = append(p.Reviews, ReviewEntry{Review: *r.Review, ID: r.ID, Reviewer: r.Actor, At: r.At})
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
// approve or request-changes counts.
func (p *PR) derive() State {
	if p.Draft {
		return StateDraft
	}
	cur := p.Current().Number
	latest := map[string]Verdict{}
	for _, r := range p.Reviews {
		if r.Revision != cur || (r.Verdict != Approve && r.Verdict != RequestChanges) {
			continue
		}
		latest[r.Reviewer.Email] = r.Verdict
	}
	state := StateOpen
	for _, v := range latest {
		if v == RequestChanges {
			return StateChangesRequested
		}
		state = StateApproved
	}
	return state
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
	if head == p.Current().Head {
		return Record{}, ruleErr("%s has not moved since revision %d (%s)", p.SourceBranch, p.Current().Number, short(head))
	}
	rev := Revision{Number: p.Current().Number + 1, Base: base, Head: head}
	return Record{Schema: Schema, ID: id, PR: p.ID, Type: RecordRevised, At: at, Actor: actor, Revision: &rev}, nil
}

// SubmitReview validates a review of the current revision.
func (p *PR) SubmitReview(id string, at time.Time, reviewer Actor, v Verdict, body string) (Record, error) {
	switch v {
	case Approve, RequestChanges, Comment, Escalate:
	default:
		return Record{}, ruleErr("unknown verdict %q", v)
	}
	if p.Terminal() {
		return Record{}, ruleErr("PR %s is %s", p.ID, p.State)
	}
	if p.Draft && v == Approve {
		return Record{}, ruleErr("PR %s is a draft and cannot be approved", p.ID)
	}
	// Default policy: no self-approval (R-POL-04).
	if v == Approve && reviewer.Email == p.Author.Email {
		return Record{}, ruleErr("authors cannot approve their own PR")
	}
	if (v == RequestChanges || v == Escalate) && body == "" {
		return Record{}, ruleErr("a %s review needs a body", v)
	}
	cur := p.Current()
	rev := Review{Revision: cur.Number, Head: cur.Head, Verdict: v, Body: body}
	return Record{Schema: Schema, ID: id, PR: p.ID, Type: RecordReviewed, At: at, Actor: reviewer, Review: &rev}, nil
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}
