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
}

// PR is the full detail of a PR, including its timeline.
type PR struct {
	PRSummary
	Description string          `json:"description"`
	Revisions   []Revision      `json:"revisions"`
	Reviews     []Review        `json:"reviews"`
	Timeline    []TimelineEvent `json:"timeline"`
}

// Revision is one recorded head of the source branch.
type Revision struct {
	Number int    `json:"number"`
	Base   string `json:"base"`
	Head   string `json:"head"`
}

// Review is one review of one revision.
type Review struct {
	ID       string    `json:"id"`
	Reviewer Actor     `json:"reviewer"`
	Revision int       `json:"revision"`
	Head     string    `json:"head"`
	Verdict  string    `json:"verdict"`
	Body     string    `json:"body,omitempty"`
	Current  bool      `json:"current"`
	At       time.Time `json:"at"`
}

// TimelineEvent is one entry in a PR's history, oldest first.
type TimelineEvent struct {
	ID      string    `json:"id"`
	Type    string    `json:"type"`
	Actor   Actor     `json:"actor"`
	At      time.Time `json:"at"`
	Summary string    `json:"summary"`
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
	PR        string `json:"pr"`
	Verdict   string `json:"verdict"`
	Body      string `json:"body"`
	AgentName string `json:"agent,omitempty"`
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
