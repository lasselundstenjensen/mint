package api

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/lasselundstenjensen/mint/schema"
)

// openComment is a line comment that waits for the fixer's answer.
type openComment struct {
	review string // ID of the review it is in
	by     string
	ReviewComment
}

// openComments are the comments the fixer has to answer: those that are not
// resolved and on which no agent had the last word.
func openComments(pr *PR) []openComment {
	var open []openComment
	for _, r := range pr.Reviews {
		if r.Retracted {
			continue
		}
		for _, c := range r.Comments {
			answered := len(c.Replies) > 0 && c.Replies[len(c.Replies)-1].Author.Kind == "agent"
			if c.ResolvedBy == nil && !answered {
				open = append(open, openComment{r.ID, r.Reviewer.Name, c})
			}
		}
	}
	return open
}

// fixerInput is what the fixer agent gets to read, as text: the issue, the
// PR with its reviews, the comments to answer, by number, and the diff.
func fixerInput(is *Issue, pr *PR, open []openComment, diff *Diff) string {
	var b strings.Builder
	writePR(&b, is, pr)
	fmt.Fprint(&b, "# Comments to answer\n\n")
	if len(open) == 0 {
		fmt.Fprint(&b, "None on a line. Do what the reviews ask for.\n\n")
	}
	for i, c := range open {
		at := fmt.Sprintf("now at lines %d-%d", c.CurrentStartLine, c.CurrentEndLine)
		if c.Outdated {
			at = "on lines that have changed since"
		}
		fmt.Fprintf(&b, "%d. %s on %s, %s: %s\n\n", i+1, c.by, c.Path, at, c.Body)
	}
	fmt.Fprintf(&b, "# Diff of revision %d\n", pr.Revision)
	for _, f := range diff.Files {
		writeDiff(&b, f)
	}
	return b.String()
}

// conflictInput is what the fixer agent gets to read when it has to move the
// PR onto its target, whose code is then in its folder.
func conflictInput(is *Issue, pr *PR, conflict string, diff *Diff) string {
	var b strings.Builder
	rev := pr.Revisions[len(pr.Revisions)-1]
	writePR(&b, is, pr)
	fmt.Fprintf(&b, "# Conflict\n\nThe pull request is approved, but %s has changed and git cannot add its commits there:\n\n%s\n\n", pr.TargetBranch, conflict)
	fmt.Fprintf(&b, "Your folder has the code of %s, without the pull request. Add its commits, one for one, and resolve what conflicts:\n\ngit cherry-pick %s..%s\n\n", pr.TargetBranch, rev.Base, rev.Head)
	fmt.Fprintf(&b, "# Diff of revision %d\n", pr.Revision)
	for _, f := range diff.Files {
		writeDiff(&b, f)
	}
	return b.String()
}

// fixerAnswer checks the fixer agent's answer and returns its replies, in the
// order of the open comments, and its question. It must answer each comment
// once (R-AGT-07).
func fixerAnswer(answer []byte, open []openComment) (replies []string, question string, err error) {
	var a struct {
		Replies []struct {
			Comment int    `json:"comment"`
			Text    string `json:"text"`
		} `json:"replies"`
		Question string `json:"question"`
	}
	refused := func(err error) ([]string, string, error) {
		return nil, "", fmt.Errorf("the fixer's answer cannot be used: %w", err)
	}
	if err := schema.Validate("fixer", answer); err != nil {
		return refused(err)
	}
	if err := json.Unmarshal(answer, &a); err != nil {
		return refused(err)
	}
	replies = make([]string, len(open))
	for _, r := range a.Replies {
		switch text := strings.TrimSpace(r.Text); {
		case r.Comment > len(open):
			return refused(fmt.Errorf("there is no comment %d", r.Comment))
		case replies[r.Comment-1] != "":
			return refused(fmt.Errorf("it answers comment %d twice", r.Comment))
		default:
			replies[r.Comment-1] = text
		}
	}
	for i, text := range replies {
		if text == "" {
			return refused(fmt.Errorf("it does not answer comment %d", i+1))
		}
	}
	return replies, strings.TrimSpace(a.Question), nil
}
