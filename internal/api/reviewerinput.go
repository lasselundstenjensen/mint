package api

import (
	"fmt"
	"strings"
)

// reviewerInput is what the reviewer agent gets to read, as text: the
// issue, the PR, what earlier reviews said, and the diff of the current
// revision (ADR 0012). The code itself is in the agent's folder.
func reviewerInput(is *Issue, pr *PR, diff *Diff) string {
	var b strings.Builder
	writePR(&b, is, pr)
	fmt.Fprintf(&b, "# Diff of revision %d\n\nA finding points to lines by the number in front of them.\n", pr.Revision)
	for _, f := range diff.Files {
		writeDiff(&b, f)
	}
	return b.String()
}

// writePR writes the issue, the PR and what its reviews said.
func writePR(b *strings.Builder, is *Issue, pr *PR) {
	fmt.Fprintf(b, "# Issue: %s\n\n%s\n\n", is.Title, is.Body)
	fmt.Fprintf(b, "# Pull request: %s\n\n%s\n\n", pr.Title, pr.Description)
	writeReviews(b, pr.Reviews)
}

func writeReviews(b *strings.Builder, reviews []Review) {
	title := "# Earlier reviews\n\n"
	for _, r := range reviews {
		if r.Retracted {
			continue
		}
		fmt.Fprintf(b, "%s%s on revision %d: %s\n", title, r.Reviewer.Name, r.Revision, r.Verdict)
		title = ""
		if r.Body != "" {
			fmt.Fprintln(b, r.Body)
		}
		if e := r.Escalation; e != nil {
			fmt.Fprintf(b, "Question: %s\n%s\n", e.Question, e.Assessment)
		}
		for _, c := range r.Comments {
			fmt.Fprintf(b, "- %s:%d-%d: %s\n", c.Path, c.StartLine, c.EndLine, c.Body)
			for _, reply := range c.Replies {
				fmt.Fprintf(b, "  - %s: %s\n", reply.Author.Name, reply.Body)
			}
			if c.ResolvedBy != nil {
				fmt.Fprintf(b, "  - resolved by %s\n", c.ResolvedBy.Name)
			}
		}
		fmt.Fprintln(b)
	}
}

// writeDiff writes a file's changes with the line numbers of the new
// version; removed lines have none.
func writeDiff(b *strings.Builder, f DiffFile) {
	from := ""
	if f.OldPath != "" {
		from = " from " + f.OldPath
	}
	fmt.Fprintf(b, "\n## %s (%s%s)\n\n", f.Path, f.Status, from)
	if len(f.Hunks) == 0 {
		fmt.Fprintln(b, "No text to show.")
	}
	for i, h := range f.Hunks {
		if i > 0 {
			fmt.Fprintln(b, "   ...")
		}
		for _, l := range h.Lines {
			switch l.Kind {
			case "added":
				fmt.Fprintf(b, "%6d + %s\n", l.NewLine, l.Text)
			case "removed":
				fmt.Fprintf(b, "%6s - %s\n", "", l.Text)
			default:
				fmt.Fprintf(b, "%6d   %s\n", l.NewLine, l.Text)
			}
		}
	}
}
