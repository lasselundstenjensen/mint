package api

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/lasselundstenjensen/mint/internal/core"
	"github.com/lasselundstenjensen/mint/schema"
)

// Authored is what an author made of an issue: the text of a PR, or a
// question that a human must answer first.
type Authored struct {
	Title       string // a Conventional Commit header
	Description string
	Question    string // if set, there is no PR yet
}

// authorInput is what the author agent gets to read, as text: the issue and
// what was said on it, such as answers to its own questions. The code is in
// the agent's folder.
func authorInput(is *Issue) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Issue: %s\n\n%s\n", is.Title, is.Body)
	for i, c := range is.Comments {
		if i == 0 {
			fmt.Fprint(&b, "\n# Comments\n")
		}
		fmt.Fprintf(&b, "\n%s: %s\n", c.Author.Name, c.Body)
	}
	return b.String()
}

// authorAnswer is what the author agent answers; see
// schema/author.schema.json.
type authorAnswer struct {
	Title    string `json:"title"`
	What     string `json:"what"`
	Why      string `json:"why"`
	Tested   string `json:"tested"`
	Question string `json:"question"`
	ADR      string `json:"adr"` // the architecture decision it needs first
}

// authorFrom checks the author agent's answer and writes the PR's
// description from it (R-AGT-05).
func authorFrom(answer []byte) (Authored, error) {
	var a authorAnswer
	err := schema.Validate("author", answer)
	if err == nil {
		err = json.Unmarshal(answer, &a)
	}
	if err == nil && a.question() == "" {
		err = a.checkPR()
	}
	if err != nil {
		return Authored{}, fmt.Errorf("the author's answer cannot be used: %w", err)
	}
	if q := a.question(); q != "" {
		return Authored{Question: q}, nil
	}
	return Authored{Title: a.Title, Description: fmt.Sprintf(
		"## What changed\n\n%s\n\n## Why\n\n%s\n\n## How it was tested\n\n%s", a.What, a.Why, a.Tested)}, nil
}

// question is what a human must answer first, empty if nothing. An author
// never writes the ADR it needs itself (R-ADR-09).
func (a authorAnswer) question() string {
	q := strings.TrimSpace(a.Question)
	if adr := strings.TrimSpace(a.ADR); adr != "" {
		q = strings.TrimSpace("This needs an architecture decision record first: " + adr + "\n\n" + q)
	}
	return q
}

// checkPR reports what is missing for a PR. The title has to be a commit
// header because a squash-rebase lands the PR under it.
func (a authorAnswer) checkPR() error {
	for _, part := range []struct{ name, text string }{
		{"what changed", a.What}, {"why", a.Why}, {"how it was tested", a.Tested},
	} {
		if strings.TrimSpace(part.text) == "" {
			return fmt.Errorf("it does not say %s", part.name)
		}
	}
	return core.CheckCommitMessage(a.Title)
}
