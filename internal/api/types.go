// Package api is mint's service API (R-ARCH-03). Every front-end, the CLI,
// agents and the v2 UI, goes through it. Its types are the JSON shapes the
// API returns; they are versioned as API v1 (R-NF-03) and kept separate from
// core types so storage can change without breaking clients.
package api

import "time"

// Version is the service API version.
const Version = "v1"

// Actor is a person or agent.
type Actor struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Kind  string `json:"kind"`
}

// PRSummary is one row of a PR list.
type PRSummary struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	State        string    `json:"state"`
	Author       Actor     `json:"author"`
	SourceBranch string    `json:"source_branch"`
	TargetBranch string    `json:"target_branch"`
	Revision     int       `json:"revision"`
	Created      time.Time `json:"created"`
	Updated      time.Time `json:"updated"`
	// NeedsHumanReview is set while the PR waits for a person: no human
	// approves the current revision, or an escalation is open. Drafts and
	// merged or closed PRs wait for nobody.
	NeedsHumanReview bool `json:"needs_human_review"`
}

// PR is the full detail of a PR, including its timeline.
type PR struct {
	PRSummary
	Description string          `json:"description"`
	Issues      []string        `json:"issues"` // linked issue IDs
	Closes      []string        `json:"closes"` // issues closed on landing ("Closes <issue>")
	Revisions   []Revision      `json:"revisions"`
	Reviews     []Review        `json:"reviews"`
	Timeline    []TimelineEvent `json:"timeline"`
	// CriticalAreas are the areas of the target branch's policy that the
	// current revision touches (R-REV-11).
	CriticalAreas []CriticalArea `json:"critical_areas"`
	// OpenEscalations are the IDs of escalate reviews that no asked human
	// has resolved yet by approving the current revision (R-REV-10).
	OpenEscalations []string `json:"open_escalations"`
	// Checks are the latest result of each check on the current revision,
	// by name (R-CHK-01).
	Checks []CheckResult `json:"checks"`
	// Landing is set once the PR has landed (R-MRG-10).
	Landing *Landing `json:"landing,omitempty"`
}

// Landing is how a PR landed.
type Landing struct {
	Strategy  string   `json:"strategy"` // rebase or squash
	Revision  int      `json:"revision"`
	Target    string   `json:"target"`
	From      string   `json:"from"` // target tip before landing
	To        string   `json:"to"`   // target tip after landing
	Commits   []string `json:"commits"`
	Approvers []string `json:"approvers"`
	Checks    []string `json:"checks"`
}

// LandInput asks mint to land a PR (ADR 0010).
type LandInput struct {
	PR        string `json:"pr"`
	Squash    bool   `json:"squash,omitempty"` // squash-rebase instead of rebase
	AgentName string `json:"agent,omitempty"`  // set when an agent asks
}

// CheckResult is one recorded result of a named check.
type CheckResult struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Status   string    `json:"status"` // pass or fail
	Revision int       `json:"revision"`
	Head     string    `json:"head"`
	Log      string    `json:"log,omitempty"`
	Actor    Actor     `json:"actor"`
	At       time.Time `json:"at"`
}

// CheckInput records the result of a check run by any runner (R-CHK-02).
// Head is the commit the check ran on; it must be the current revision's.
type CheckInput struct {
	PR        string `json:"pr"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	Head      string `json:"head"`
	Log       string `json:"log,omitempty"`
	AgentName string `json:"agent,omitempty"`
}

// CriticalArea is a critical area a PR touches, with the changed paths
// inside it and the people who own it.
type CriticalArea struct {
	Name   string   `json:"name"`
	Paths  []string `json:"paths"`
	Owners []string `json:"owners"`
}

// Revision is one recorded head of the source branch, or a rebased result
// that landing kept on the Rebased ref because it changed the patch.
type Revision struct {
	Number  int    `json:"number"`
	Base    string `json:"base"`
	Head    string `json:"head"`
	Rebased string `json:"rebased,omitempty"`
}

// Review is one review of one revision.
type Review struct {
	ID         string          `json:"id"`
	Reviewer   Actor           `json:"reviewer"`
	Run        *AgentRun       `json:"run,omitempty"` // when an agent that mint started wrote it
	Revision   int             `json:"revision"`
	Head       string          `json:"head"`
	Verdict    string          `json:"verdict"`
	Body       string          `json:"body,omitempty"`
	Current    bool            `json:"current"` // of the current revision
	Retracted  bool            `json:"retracted"`
	Amendments []string        `json:"amendments"` // IDs of edits and retractions
	Comments   []ReviewComment `json:"comments"`
	Escalation *Escalation     `json:"escalation,omitempty"` // on escalate reviews
	At         time.Time       `json:"at"`
}

// Escalation is what an escalate review asks of a human (R-REV-09).
type Escalation struct {
	Trigger    string   `json:"trigger"` // critical-area, critical-finding, low-confidence or judgement
	Rule       string   `json:"rule,omitempty"`
	Question   string   `json:"question"`
	Assessment string   `json:"assessment"`
	Owners     []string `json:"owners"` // emails of the humans asked; empty: any human
}

// EscalationInput is the escalation part of an escalate review. For a
// critical-area escalation with no owners, mint asks the owners of the
// touched area named by Rule, or of every touched area when Rule is empty.
type EscalationInput = Escalation

// ReviewComment is a comment anchored to lines of a file at the reviewed
// commit (R-REV-02). On the current revision it is either placed at its
// lines there, which may have shifted, or marked outdated when those lines
// changed; it is never moved silently.
type ReviewComment struct {
	Path      string `json:"path"`
	StartLine int    `json:"start_line"` // at Commit
	EndLine   int    `json:"end_line"`
	Body      string `json:"body"`
	Commit    string `json:"commit"`
	Revision  int    `json:"revision"`
	Outdated  bool   `json:"outdated"`
	// Where the lines are in the current revision's head; 0 when outdated.
	CurrentStartLine int `json:"current_start_line"`
	CurrentEndLine   int `json:"current_end_line"`
	// The comment's thread. Number names the comment in its review, from 1.
	Number     int     `json:"number"`
	Replies    []Reply `json:"replies"`               // oldest first
	ResolvedBy *Actor  `json:"resolved_by,omitempty"` // set while the thread is resolved
}

// Reply is one answer to a line comment.
type Reply struct {
	ID     string    `json:"id"`
	Author Actor     `json:"author"`
	Body   string    `json:"body"`
	At     time.Time `json:"at"`
}

// ThreadInput answers a line comment, or resolves or reopens its thread.
type ThreadInput struct {
	PR        string `json:"pr"`
	Review    string `json:"review"`
	Comment   int    `json:"comment"` // the ReviewComment's Number
	Action    string `json:"action"`  // reply, resolve or reopen
	Body      string `json:"body"`    // the reply
	AgentName string `json:"agent,omitempty"`
}

// CommentInput is a comment anchored to lines of the current revision's
// head. EndLine defaults to StartLine.
type CommentInput struct {
	Path      string `json:"path"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line,omitempty"`
	Body      string `json:"body"`
}

// AmendInput edits the body of, or retracts, one of the caller's reviews.
type AmendInput struct {
	PR        string `json:"pr"`
	Review    string `json:"review"`
	Body      string `json:"body"`
	Retract   bool   `json:"retract"`
	AgentName string `json:"agent,omitempty"`
}

// Diff is the change between two commits of a PR (R-PR-05).
type Diff struct {
	PR           string     `json:"pr"`
	FromRevision int        `json:"from_revision"` // 0: the revision's merge base
	ToRevision   int        `json:"to_revision"`
	From         string     `json:"from"`
	To           string     `json:"to"`
	Files        []DiffFile `json:"files"`
	Patch        string     `json:"patch"` // exactly git diff From To
}

// DiffFile is one changed file. Additions and deletions are -1 for binary
// files.
type DiffFile struct {
	Path      string `json:"path"`
	OldPath   string `json:"old_path,omitempty"`
	Status    string `json:"status"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	// Hunks are the file's part of the patch, line by line; none for
	// binary files and pure renames.
	Hunks []DiffHunk `json:"hunks"`
}

// DiffHunk is a run of changed lines with the unchanged lines around it.
type DiffHunk struct {
	Lines []DiffLine `json:"lines"`
}

// DiffLine is one line of a diff. Its line number is 0 for the side of
// the diff it is not on.
type DiffLine struct {
	Kind      string `json:"kind"` // unchanged, added or removed
	OldLine   int    `json:"old_line"`
	NewLine   int    `json:"new_line"`
	Text      string `json:"text"`
	NoNewline bool   `json:"no_newline,omitempty"` // the file ends here without a newline
}

// SyncResult reports a sync of records with a remote (R-PR-07).
type SyncResult struct {
	Remote    string   `json:"remote"`
	Fetched   int      `json:"fetched"`
	Created   []string `json:"created"`
	Forwarded []string `json:"forwarded"`
	Merged    []string `json:"merged"`
	Conflicts []string `json:"conflicts"`
	Pushed    bool     `json:"pushed"`
}

// TimelineEvent is one entry in a PR's history, oldest first.
type TimelineEvent struct {
	ID      string    `json:"id"`
	Type    string    `json:"type"`
	Actor   Actor     `json:"actor"`
	At      time.Time `json:"at"`
	Summary string    `json:"summary"`
	Run     *AgentRun `json:"run,omitempty"` // when an agent that mint started did this
}

// AgentRun is the run of an agent that led to a review or timeline entry
// (R-AGT-03).
type AgentRun struct {
	ID        string `json:"id"`
	Version   string `json:"version"`
	Model     string `json:"model"`
	Config    string `json:"config"` // SHA-256 of the agent's config and prompt
	Issue     string `json:"issue"`
	StartedBy Actor  `json:"started_by"`
}

// OpenPRInput are the fields for opening a PR.
type OpenPRInput struct {
	Title        string `json:"title"`
	Description  string `json:"description"`
	SourceBranch string `json:"source_branch"` // default: current branch
	TargetBranch string `json:"target_branch"` // default: main
	Draft        bool   `json:"draft"`
	AgentName    string `json:"agent,omitempty"` // set when an agent acts
}

// ReviewInput are the fields for submitting a review.
type ReviewInput struct {
	PR string `json:"pr"`
	// Revision is the one the reviewer looked at. When it is given and no
	// longer the current one, the review is refused.
	Revision  int            `json:"revision,omitempty"`
	Verdict   string         `json:"verdict"`
	Body      string         `json:"body"`
	Comments  []CommentInput `json:"comments,omitempty"`
	AgentName string         `json:"agent,omitempty"`
	// Escalation is required with the escalate verdict and not allowed
	// with the others. An escalate review takes no Body or Comments.
	Escalation *EscalationInput `json:"escalation,omitempty"`
}

// InitResult reports what mint init did.
type InitResult struct {
	From    int      `json:"from_layout"` // 0 when mint was not set up
	Layout  int      `json:"layout"`      // the layout now in place
	Commits []Commit `json:"commits"`     // one per step, oldest first
	Remotes []string `json:"remotes"`     // remotes set up to carry refs/mint/*
}

// Commit is a git commit mint made.
type Commit struct {
	SHA     string `json:"sha"`
	Message string `json:"message"`
}

// IssueSummary is one row of an issue list.
type IssueSummary struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	State     string    `json:"state"`
	Author    Actor     `json:"author"`
	Labels    []string  `json:"labels"`
	Assignees []string  `json:"assignees"`
	Links     []string  `json:"links"` // linked PR IDs
	Created   time.Time `json:"created"`
	Updated   time.Time `json:"updated"`
	Question  *Comment  `json:"question,omitempty"` // what an agent asked and no human has answered yet
}

// Issue is the full detail of an issue, including its timeline (R-ISS-04).
type Issue struct {
	IssueSummary
	Body     string          `json:"body"`
	Comments []Comment       `json:"comments"`
	Timeline []TimelineEvent `json:"timeline"`
}

// Comment is one comment on an issue.
type Comment struct {
	ID     string    `json:"id"`
	Author Actor     `json:"author"`
	At     time.Time `json:"at"`
	Body   string    `json:"body"`
}

// AddIssueInput are the fields for adding an issue.
type AddIssueInput struct {
	Title     string `json:"title"`
	Body      string `json:"body"`
	AgentName string `json:"agent,omitempty"`
}

// IssueFilter selects issues. Empty fields match everything.
type IssueFilter struct {
	State string `json:"state,omitempty"` // open or closed
	Label string `json:"label,omitempty"`
}

// LabelOption is one label allowed by .mint/labels.yaml.
type LabelOption struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	BuiltIn     bool   `json:"built_in"`
}

// LabelView is what `mint label` shows: every open issue with its labels,
// and the label options (R-CLI-07).
type LabelView struct {
	Issues  []IssueSummary `json:"issues"`
	Options []LabelOption  `json:"options"`
}

// Status is the overview `mint status` shows (R-CLI-08).
type Status struct {
	Issues  IssueCounts `json:"issues"`
	PRs     PRCounts    `json:"prs"`
	Factory Factory     `json:"factory"`
}

// IssueCounts counts issues. In progress means open with a linked PR
// that is not merged or closed.
type IssueCounts struct {
	Open       int `json:"open"`
	InProgress int `json:"in_progress"`
	Done       int `json:"done"`
}

// PRCounts counts PRs. Awaiting human review counts the PRs whose
// NeedsHumanReview is set.
type PRCounts struct {
	Open                int `json:"open"`
	AwaitingHumanReview int `json:"awaiting_human_review"`
	Merged              int `json:"merged"`
}

// Factory says what a run in this clone is working on (R-CLI-08). Running
// without issues means that it is between two.
type Factory struct {
	Running bool     `json:"running"`
	Issues  []string `json:"issues"`
}
