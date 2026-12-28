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
	RecordAmended  RecordType = "review.amended"
	RecordClosed   RecordType = "pr.closed"
	RecordReopened RecordType = "pr.reopened"
	RecordReady    RecordType = "pr.ready"
	RecordDrafted  RecordType = "pr.drafted"
	RecordChecked  RecordType = "check.recorded"
	RecordLanded   RecordType = "pr.landed"

	RecordReplied        RecordType = "thread.replied"
	RecordResolved       RecordType = "thread.resolved"
	RecordThreadReopened RecordType = "thread.reopened"

	RecordIssueOpened     RecordType = "issue.opened"
	RecordIssueEdited     RecordType = "issue.edited"
	RecordIssueLabelled   RecordType = "issue.labelled"
	RecordIssueUnlabelled RecordType = "issue.unlabelled"
	RecordIssueAssigned   RecordType = "issue.assigned"
	RecordIssueUnassigned RecordType = "issue.unassigned"
	RecordIssueCommented  RecordType = "issue.commented"
	RecordIssueClosed     RecordType = "issue.closed"
	RecordIssueReopened   RecordType = "issue.reopened"
	RecordIssueLinked     RecordType = "issue.linked"
)

// Kind is the kind of item a record belongs to. Each item is stored on its
// own, e.g. refs/mint/<kind>/<id> in local mode (ADR 0002).
type Kind string

const (
	KindPR    Kind = "pr"
	KindIssue Kind = "issue"
)

// Kind returns the kind of item the record belongs to.
func (r Record) Kind() Kind {
	if r.Issue != "" {
		return KindIssue
	}
	return KindPR
}

// Item returns the ID of the PR or issue the record belongs to.
func (r Record) Item() string {
	if r.Issue != "" {
		return r.Issue
	}
	return r.PR
}

// Creates reports whether the record creates its item.
func (r Record) Creates() bool { return r.Type == RecordOpened || r.Type == RecordIssueOpened }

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
	Schema   int           `json:"schema"`
	ID       string        `json:"id"`
	PR       string        `json:"pr,omitempty"`
	Issue    string        `json:"issue,omitempty"`
	Type     RecordType    `json:"type"`
	At       time.Time     `json:"at"`
	Actor    Actor         `json:"actor"`
	Run      *AgentRun     `json:"run,omitempty"` // set when an agent that mint started did this
	Opened   *Opened       `json:"opened,omitempty"`
	Revision *Revision     `json:"revision,omitempty"`
	Review   *Review       `json:"review,omitempty"`
	Amend    *Amend        `json:"amend,omitempty"`   // review.amended
	Check    *Check        `json:"check,omitempty"`   // check.recorded
	Landing  *Landing      `json:"landing,omitempty"` // pr.landed
	Thread   *ThreadChange `json:"thread,omitempty"`  // thread.replied, thread.resolved, thread.reopened

	IssueOpened *IssueText `json:"issue_opened,omitempty"` // issue.opened
	Edit        *IssueText `json:"edit,omitempty"`         // issue.edited: the new title and body
	Label       string     `json:"label,omitempty"`        // issue.labelled, issue.unlabelled
	Assignee    string     `json:"assignee,omitempty"`     // issue.assigned, issue.unassigned (email)
	Comment     string     `json:"comment,omitempty"`      // issue.commented
	Link        string     `json:"link,omitempty"`         // issue.linked: a PR ID
}

// AgentRun says which run of an agent led to a record, and with what setup
// (R-AGT-03, R-REV-05). The agent itself is the record's actor.
type AgentRun struct {
	ID        string `json:"id"`         // names the run's log
	Version   string `json:"version"`    // of the agent
	Model     string `json:"model"`      // model ID
	Config    string `json:"config"`     // SHA-256 of the agent's config and prompt
	Issue     string `json:"issue"`      // the issue the run worked on
	StartedBy Actor  `json:"started_by"` // the human who runs mint
}

// IssueText is an issue's title and body (R-ISS-01).
type IssueText struct {
	Title string `json:"title"`
	Body  string `json:"body"`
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
	// Rebased is the mint ref holding a revision that landing made by
	// rebasing, because the rebase changed the patch (R-MRG-06). It is
	// empty for a revision of the source branch.
	Rebased string `json:"rebased,omitempty"`
}

// Verdict is a reviewer's decision (R-REV-01).
type Verdict string

const (
	Approve        Verdict = "approve"
	RequestChanges Verdict = "request-changes"
	Comment        Verdict = "comment"
	Escalate       Verdict = "escalate"
)

// Review is one review of one revision (R-REV-01), with comments anchored
// to lines of that revision (R-REV-02).
type Review struct {
	Revision int           `json:"revision"`
	Head     string        `json:"head"`
	Verdict  Verdict       `json:"verdict"`
	Body     string        `json:"body"`
	Comments []LineComment `json:"comments,omitempty"`
	// Escalation is set on escalate reviews only (R-REV-09).
	Escalation *Escalation `json:"escalation,omitempty"`
}

// LineComment is a review comment anchored to a line range of a file at the
// reviewed head commit (R-REV-02). Lines count from 1 in the new version of
// the file and must lie in the revision's diff.
type LineComment struct {
	Path      string `json:"path"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Body      string `json:"body"`
}

// Amend changes or retracts an earlier review by its reviewer (R-REV-04).
// The earlier record is never changed.
type Amend struct {
	Review    string `json:"review"`              // ID of the review.submitted record
	Body      string `json:"body,omitempty"`      // the new body, when not retracted
	Retracted bool   `json:"retracted,omitempty"` // the review's verdict no longer counts
}
