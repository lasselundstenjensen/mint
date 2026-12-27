package core

import (
	"fmt"
	"strings"
	"time"
)

// ThreadChange is a reply to a line comment, or the resolving or reopening
// of its thread (R-ARCH-04). A line comment has no ID of its own, so it is
// named by its review and its place in it.
type ThreadChange struct {
	Review  string `json:"review"`         // ID of the review.submitted record
	Comment int    `json:"comment"`        // which of its line comments, from 1
	Body    string `json:"body,omitempty"` // thread.replied only
}

// Thread is what followed a line comment.
type Thread struct {
	Replies    []Reply // oldest first
	ResolvedBy *Actor  // nil while the thread is open
}

// Reply is one answer in a thread.
type Reply struct {
	ID     string
	Author Actor
	At     time.Time
	Body   string
}

// Reply validates an answer to a line comment and returns its record. A
// reply leaves a resolved thread resolved.
func (p *PR) Reply(id string, at time.Time, actor Actor, review string, comment int, body string) (Record, error) {
	if _, err := p.changeableThread(review, comment); err != nil {
		return Record{}, err
	}
	if strings.TrimSpace(body) == "" {
		return Record{}, ruleErr("a reply needs a body")
	}
	if err := CheckSameRepo(body); err != nil {
		return Record{}, err
	}
	return p.threadRecord(id, at, actor, RecordReplied, ThreadChange{Review: review, Comment: comment, Body: body}), nil
}

// ResolveThread marks a line comment's thread as settled. Anyone may do so.
func (p *PR) ResolveThread(id string, at time.Time, actor Actor, review string, comment int) (Record, error) {
	th, err := p.changeableThread(review, comment)
	if err != nil {
		return Record{}, err
	}
	if th.ResolvedBy != nil {
		return Record{}, ruleErr("the thread is already resolved")
	}
	return p.threadRecord(id, at, actor, RecordResolved, ThreadChange{Review: review, Comment: comment}), nil
}

// ReopenThread opens a resolved thread again. Anyone may do so.
func (p *PR) ReopenThread(id string, at time.Time, actor Actor, review string, comment int) (Record, error) {
	th, err := p.changeableThread(review, comment)
	if err != nil {
		return Record{}, err
	}
	if th.ResolvedBy == nil {
		return Record{}, ruleErr("the thread is not resolved")
	}
	return p.threadRecord(id, at, actor, RecordThreadReopened, ThreadChange{Review: review, Comment: comment}), nil
}

func (p *PR) threadRecord(id string, at time.Time, actor Actor, t RecordType, c ThreadChange) Record {
	return Record{Schema: Schema, ID: id, PR: p.ID, Type: t, At: at, Actor: actor, Thread: &c}
}

// changeableThread finds a thread on a PR that still accepts changes.
func (p *PR) changeableThread(review string, comment int) (*Thread, error) {
	th := p.thread(review, comment)
	if th == nil {
		return nil, fmt.Errorf("line comment %d of review %s: %w", comment, review, ErrNotFound)
	}
	if p.Terminal() {
		return nil, ruleErr("PR %s is %s", p.ID, p.State)
	}
	return th, nil
}

// thread returns the thread of a review's line comment, or nil.
func (p *PR) thread(review string, comment int) *Thread {
	rv := p.review(review)
	if rv == nil || comment < 1 || comment > len(rv.Threads) {
		return nil
	}
	return &rv.Threads[comment-1]
}

// applyThread replays a thread record. Two clones may both have resolved a
// thread before syncing; the first one counts.
func (p *PR) applyThread(r Record) error {
	th := p.thread(r.Thread.Review, r.Thread.Comment)
	if th == nil {
		return fmt.Errorf("record %s: unknown line comment %d of review %s", r.ID, r.Thread.Comment, r.Thread.Review)
	}
	switch r.Type {
	case RecordReplied:
		th.Replies = append(th.Replies, Reply{ID: r.ID, Author: r.Actor, At: r.At, Body: r.Thread.Body})
	case RecordResolved:
		if th.ResolvedBy == nil {
			th.ResolvedBy = &r.Actor
		}
	case RecordThreadReopened:
		th.ResolvedBy = nil
	}
	return nil
}
