package api

import "testing"

// TestReviewerInput is the text the reviewer agent works from: the issue,
// the PR, what earlier reviews said, and the diff. The numbers in the diff
// are the lines a finding points to.
func TestReviewerInput(t *testing.T) {
	issue := &Issue{IssueSummary: IssueSummary{ID: "I1", Title: "Greet by name"}, Body: "Say hello to the user."}
	pr := &PR{
		PRSummary:   PRSummary{ID: "P1", Title: "feat: greet by name", Revision: 2},
		Description: "Adds the name.",
		Reviews: []Review{{
			Revision: 1, Verdict: "request-changes", Reviewer: Actor{Name: "reviewer"}, Body: "Close.",
			Comments: []ReviewComment{{Path: "hi.go", StartLine: 1, EndLine: 1, Body: "Wrong name.",
				Replies: []Reply{{Author: Actor{Name: "fixer"}, Body: "Fixed."}}, ResolvedBy: &Actor{Name: "fixer"}}},
		}, {
			Revision: 1, Verdict: "approve", Reviewer: Actor{Name: "Bob"}, Body: "Never mind.", Retracted: true,
		}},
	}
	diff := &Diff{Files: []DiffFile{
		{Path: "hi.go", Status: "modified", Hunks: []DiffHunk{
			{Lines: []DiffLine{
				{Kind: "unchanged", OldLine: 9, NewLine: 9, Text: "func hi() {"},
				{Kind: "removed", OldLine: 10, Text: `	print("hi")`},
				{Kind: "added", NewLine: 10, Text: `	print("hi", name)`},
			}},
			{Lines: []DiffLine{{Kind: "added", NewLine: 40, Text: "// end"}}},
		}},
		{Path: "new.png", OldPath: "old.png", Status: "renamed"},
	}}
	want := `# Issue: Greet by name

Say hello to the user.

# Pull request: feat: greet by name

Adds the name.

# Earlier reviews

reviewer on revision 1: request-changes
Close.
- hi.go:1-1: Wrong name.
  - fixer: Fixed.
  - resolved by fixer

# Diff of revision 2

A finding points to lines by the number in front of them.

## hi.go (modified)

     9   func hi() {
       - 	print("hi")
    10 + 	print("hi", name)
   ...
    40 + // end

## new.png (renamed from old.png)

No text to show.
`
	if got := reviewerInput(issue, pr, diff); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	pr.Reviews = nil
	if got := reviewerInput(issue, pr, &Diff{}); got != "# Issue: Greet by name\n\nSay hello to the user.\n\n# Pull request: feat: greet by name\n\nAdds the name.\n\n# Diff of revision 2\n\nA finding points to lines by the number in front of them.\n" {
		t.Errorf("without reviews and changes:\n%s", got)
	}
}
