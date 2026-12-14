package core

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// IssueState is an issue state (R-ISS-01).
type IssueState string

const (
	IssueOpen   IssueState = "open"
	IssueClosed IssueState = "closed"
)

// Issue is the state of an issue derived from its records (R-ISS-01).
type Issue struct {
	ID        string
	Title     string
	Body      string
	Author    Actor
	State     IssueState
	Labels    []string // sorted
	Assignees []string // emails, sorted
	Links     []string // linked PR IDs, in link order
	Comments  []IssueComment
	Created   time.Time
	Updated   time.Time
	Records   []Record
}

// IssueComment is one comment on an issue.
type IssueComment struct {
	ID     string
	Author Actor
	At     time.Time
	Body   string
}

// HasLabel reports whether the issue carries label.
func (i *Issue) HasLabel(label string) bool {
	for _, l := range i.Labels {
		if l == label {
			return true
		}
	}
	return false
}

// ReplayIssue builds an issue from its records in ID order (R-ISS-04).
func ReplayIssue(records []Record) (*Issue, error) {
	if len(records) == 0 {
		return nil, errors.New("no records")
	}
	recs := append([]Record(nil), records...)
	sort.Slice(recs, func(i, j int) bool { return recs[i].ID < recs[j].ID })
	first := recs[0]
	if first.Type != RecordIssueOpened || first.IssueOpened == nil {
		return nil, fmt.Errorf("issue %s: first record is %q, want %q", first.Issue, first.Type, RecordIssueOpened)
	}
	is := &Issue{ID: first.Issue, Title: first.IssueOpened.Title, Body: first.IssueOpened.Body,
		Author: first.Actor, State: IssueOpen, Created: first.At, Records: recs,
		Labels: []string{}, Assignees: []string{}, Links: []string{}, Comments: []IssueComment{}}
	for _, r := range recs {
		if r.Schema != Schema {
			return nil, fmt.Errorf("record %s: unsupported schema %d", r.ID, r.Schema)
		}
		switch r.Type {
		case RecordIssueOpened:
			if r.ID != first.ID {
				return nil, fmt.Errorf("record %s: issue %s opened twice", r.ID, r.Issue)
			}
		case RecordIssueEdited:
			is.Title, is.Body = r.Edit.Title, r.Edit.Body
		case RecordIssueLabelled:
			is.Labels = addSorted(is.Labels, r.Label)
		case RecordIssueUnlabelled:
			is.Labels = remove(is.Labels, r.Label)
		case RecordIssueAssigned:
			is.Assignees = addSorted(is.Assignees, r.Assignee)
		case RecordIssueUnassigned:
			is.Assignees = remove(is.Assignees, r.Assignee)
		case RecordIssueCommented:
			is.Comments = append(is.Comments, IssueComment{ID: r.ID, Author: r.Actor, At: r.At, Body: r.Comment})
		case RecordIssueClosed:
			is.State = IssueClosed
		case RecordIssueReopened:
			is.State = IssueOpen
		case RecordIssueLinked:
			if !contains(is.Links, r.Link) {
				is.Links = append(is.Links, r.Link)
			}
		default:
			return nil, fmt.Errorf("record %s: unknown issue record type %q", r.ID, r.Type)
		}
	}
	is.Updated = recs[len(recs)-1].At
	return is, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// addSorted and remove tolerate replays of concurrent records from two
// clones (the same label added twice), so replay never fails on them.
func addSorted(list []string, s string) []string {
	if contains(list, s) {
		return list
	}
	list = append(list, s)
	sort.Strings(list)
	return list
}

func remove(list []string, s string) []string {
	out := list[:0:0]
	for _, x := range list {
		if x != s {
			out = append(out, x)
		}
	}
	return out
}

func (i *Issue) record(id string, at time.Time, actor Actor, t RecordType) Record {
	return Record{Schema: Schema, ID: id, Issue: i.ID, Type: t, At: at, Actor: actor}
}

// OpenIssue validates a new issue and returns its first record. New issues
// carry no labels (R-CLI-06).
func OpenIssue(id string, at time.Time, author Actor, title, body string) (Record, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Record{}, ruleErr("an issue needs a title: give a non-empty one")
	}
	if strings.ContainsAny(title, "\n\r") {
		return Record{}, ruleErr("an issue title is one line: put details in the body")
	}
	if err := CheckSameRepo(title + "\n" + body); err != nil {
		return Record{}, err
	}
	return Record{Schema: Schema, ID: id, Issue: id, Type: RecordIssueOpened, At: at, Actor: author,
		IssueOpened: &IssueText{Title: title, Body: body}}, nil
}

// Edit changes the title and body.
func (i *Issue) Edit(id string, at time.Time, actor Actor, title, body string) (Record, error) {
	title = strings.TrimSpace(title)
	switch {
	case title == "":
		return Record{}, ruleErr("an issue needs a title: give a non-empty one")
	case strings.ContainsAny(title, "\n\r"):
		return Record{}, ruleErr("an issue title is one line: put details in the body")
	case title == i.Title && body == i.Body:
		return Record{}, ruleErr("issue %s already has this title and body", i.ID)
	}
	if err := CheckSameRepo(title + "\n" + body); err != nil {
		return Record{}, err
	}
	r := i.record(id, at, actor, RecordIssueEdited)
	r.Edit = &IssueText{Title: title, Body: body}
	return r, nil
}

// SetLabel adds or removes one label. allowed holds the labels of
// `.mint/labels.yaml` (R-ISS-05).
func (i *Issue) SetLabel(id string, at time.Time, actor Actor, label string, add bool, allowed func(string) bool) (Record, error) {
	if add && !allowed(label) {
		return Record{}, ruleErr("label %q is not in .mint/labels.yaml: add it there in a PR, or pick a listed label", label)
	}
	has := i.HasLabel(label)
	switch {
	case add && has:
		return Record{}, ruleErr("issue %s already has label %q", i.ID, label)
	case !add && !has:
		return Record{}, ruleErr("issue %s does not have label %q", i.ID, label)
	}
	t := RecordIssueLabelled
	if !add {
		t = RecordIssueUnlabelled
	}
	r := i.record(id, at, actor, t)
	r.Label = label
	return r, nil
}

// SetAssignee adds or removes one assignee, named by email.
func (i *Issue) SetAssignee(id string, at time.Time, actor Actor, email string, add bool) (Record, error) {
	if email == "" || strings.ContainsAny(email, " \n") {
		return Record{}, ruleErr("an assignee is an email address")
	}
	has := contains(i.Assignees, email)
	switch {
	case add && has:
		return Record{}, ruleErr("%s is already assigned to issue %s", email, i.ID)
	case !add && !has:
		return Record{}, ruleErr("%s is not assigned to issue %s", email, i.ID)
	}
	t := RecordIssueAssigned
	if !add {
		t = RecordIssueUnassigned
	}
	r := i.record(id, at, actor, t)
	r.Assignee = email
	return r, nil
}

// AddComment records a comment.
func (i *Issue) AddComment(id string, at time.Time, actor Actor, body string) (Record, error) {
	if strings.TrimSpace(body) == "" {
		return Record{}, ruleErr("a comment needs a body: give some text")
	}
	if err := CheckSameRepo(body); err != nil {
		return Record{}, err
	}
	r := i.record(id, at, actor, RecordIssueCommented)
	r.Comment = body
	return r, nil
}

// SetState closes or reopens the issue.
func (i *Issue) SetState(id string, at time.Time, actor Actor, state IssueState) (Record, error) {
	switch {
	case state != IssueOpen && state != IssueClosed:
		return Record{}, ruleErr("unknown issue state %q: use open or closed", state)
	case state == i.State:
		return Record{}, ruleErr("issue %s is already %s", i.ID, state)
	}
	t := RecordIssueClosed
	if state == IssueOpen {
		t = RecordIssueReopened
	}
	return i.record(id, at, actor, t), nil
}

// LinkPR links the issue to a PR of the same repository (R-ISS-03). The
// caller checks that the PR exists.
func (i *Issue) LinkPR(id string, at time.Time, actor Actor, pr string) (Record, error) {
	if !ValidID(pr) {
		return Record{}, ruleErr("%q is not a PR ID of this repository", pr)
	}
	if contains(i.Links, pr) {
		return Record{}, ruleErr("issue %s is already linked to PR %s", i.ID, pr)
	}
	r := i.record(id, at, actor, RecordIssueLinked)
	r.Link = pr
	return r, nil
}

// crossRepo matches references to other repositories: owner/repo#12 and
// links to issues or pull requests on a forge.
var crossRepo = regexp.MustCompile(`(?i)\b[\w.-]+/[\w.-]+#[0-9]+\b|https?://\S+/(issues|pull|pulls|merge_requests)/[0-9]+`)

// CheckSameRepo rejects text that references issues or PRs in other
// repositories: mint works on exactly one repository (R-CORE-07).
func CheckSameRepo(text string) error {
	if m := crossRepo.FindString(text); m != "" {
		return ruleErr("%q refers to another repository; mint works on one repository only, so refer to issues and PRs by their mint ID", m)
	}
	return nil
}
