// Package core holds mint's domain model and rules. It depends on no backend
// or front-end (R-ARCH-02).
package core

import "time"

// Schema is the version of the record format (R-NF-03).
const Schema = 1

// RecordType names the kind of change a record describes.
type RecordType string

const (
	RecordOpened   RecordType = "pr.opened"
	RecordRevised  RecordType = "pr.revised"
	RecordReviewed RecordType = "review.submitted"
)

// Actor is a person or agent acting on mint (R-CORE-05).
type Actor struct {
	Name  string    `json:"name"`
	Email string    `json:"email"`
	Kind  ActorKind `json:"kind"`
}

// ActorKind tells humans and agents apart (R-REV-01).
type ActorKind string

const (
	Human ActorKind = "human"
	Agent ActorKind = "agent"
)

// Record is one append-only entry in a PR's history (R-REV-04). A PR's
// current state is derived by replaying its records in ID order, and the
// same list is the timeline a UI shows.
type Record struct {
	Schema   int        `json:"schema"`
	ID       string     `json:"id"`
	PR       string     `json:"pr"`
	Type     RecordType `json:"type"`
	At       time.Time  `json:"at"`
	Actor    Actor      `json:"actor"`
	Opened   *Opened    `json:"opened,omitempty"`
	Revision *Revision  `json:"revision,omitempty"`
	Review   *Review    `json:"review,omitempty"`
}

// Opened holds the fields set when a PR is opened (R-PR-01).
type Opened struct {
	Title        string `json:"title"`
	Description  string `json:"description"`
	SourceBranch string `json:"source_branch"`
	TargetBranch string `json:"target_branch"`
	Draft        bool   `json:"draft,omitempty"`
}

// Revision is one recorded head of the source branch (R-PR-04).
type Revision struct {
	Number int    `json:"number"`
	Base   string `json:"base"`
	Head   string `json:"head"`
}

// Verdict is a reviewer's decision (R-REV-01).
type Verdict string

const (
	Approve        Verdict = "approve"
	RequestChanges Verdict = "request-changes"
	Comment        Verdict = "comment"
	Escalate       Verdict = "escalate"
)

// Review is one review of one revision (R-REV-01). Anchored comments
// (R-REV-02) and escalation details (R-REV-09) are not modelled yet.
type Review struct {
	Revision int     `json:"revision"`
	Head     string  `json:"head"`
	Verdict  Verdict `json:"verdict"`
	Body     string  `json:"body"`
}
