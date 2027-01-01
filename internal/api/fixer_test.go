package api

import (
	"slices"
	"strings"
	"testing"
)

// TestFixerInput: the fixer reads the PR as the reviewer does, and gets the
// comments that still need an answer, by number.
//
//	comment                              to answer
//	----------------------------------   ---------
//	no replies                           1
//	a person answered the fixer's reply  2
//	the fixer replied last               -
//	resolved                             -
//	in a retracted review                -
func TestFixerInput(t *testing.T) {
	fixer, bob := Actor{Name: "fixer", Kind: "agent"}, Actor{Name: "Bob", Kind: "human"}
	fixed, why := Reply{Author: fixer, Body: "Fixed."}, Reply{Author: bob, Body: "Not on Mondays."}
	pr := &PR{
		PRSummary:   PRSummary{Title: "feat: greet", Revision: 3},
		Description: "Greets.",
		Reviews: []Review{{ID: "R1", Revision: 1, Verdict: "request-changes", Reviewer: bob, Comments: []ReviewComment{
			{Number: 1, Path: "hi.go", StartLine: 1, EndLine: 2, CurrentStartLine: 4, CurrentEndLine: 5, Body: "No test."},
			{Number: 2, Path: "hi.go", StartLine: 7, EndLine: 7, Outdated: true, Body: "Wrong day.", Replies: []Reply{fixed, why}},
			{Number: 3, Path: "hi.go", StartLine: 8, EndLine: 8, Body: "Typo.", Replies: []Reply{fixed}},
			{Number: 4, Path: "hi.go", StartLine: 9, EndLine: 9, Body: "Hm.", ResolvedBy: &bob},
		}}, {ID: "R2", Reviewer: bob, Retracted: true, Comments: []ReviewComment{{Number: 1, Body: "Never mind."}}}},
	}
	diff := &Diff{Files: []DiffFile{{Path: "hi.go", Status: "added", Hunks: []DiffHunk{{Lines: []DiffLine{{Kind: "added", NewLine: 1, Text: "package hi"}}}}}}}
	open := openComments(pr)
	if len(open) != 2 || open[0].review != "R1" || open[0].Number != 1 || open[1].Number != 2 {
		t.Fatalf("open: %+v", open)
	}
	got := fixerInput(&Issue{IssueSummary: IssueSummary{Title: "Greet"}, Body: "Say hello."}, pr, open, diff)
	_, rest, _ := strings.Cut(got, "# Comments to answer\n")
	if !strings.HasPrefix(got, "# Issue: Greet\n\nSay hello.\n\n# Pull request: feat: greet\n") || rest != `
1. Bob on hi.go, now at lines 4-5: No test.

2. Bob on hi.go, on lines that have changed since: Wrong day.

# Diff of revision 3

## hi.go (added)

     1 + package hi
` {
		t.Errorf("got:\n%s", got)
	}
	if got := fixerInput(&Issue{}, pr, nil, diff); !strings.Contains(got, "None on a line. Do what the reviews ask for.") {
		t.Errorf("without open comments:\n%s", got)
	}
}

// TestFixerAnswer: every open comment gets exactly one reply, in the order
// of the comments; any other answer is refused (R-AGT-07).
func TestFixerAnswer(t *testing.T) {
	open := make([]openComment, 2)
	const one, two = `{"comment":1,"text":"Added a test."}`, `{"comment":2,"text":"It is right on Mondays too."}`
	for name, c := range map[string]struct {
		open    []openComment
		replies string
		wrong   string // empty if the answer is good
	}{
		"both":            {open, two + "," + one, ""},
		"nothing to say":  {nil, "", ""},
		"one missing":     {open, two, "does not answer comment 1"},
		"twice":           {open, one + "," + two + "," + one, "answers comment 1 twice"},
		"unknown comment": {open, one + "," + two + `,{"comment":3,"text":"Hm."}`, "no comment 3"},
		"blank":           {open, two + `,{"comment":1,"text":" "}`, "does not answer comment 1"},
		"no text":         {open, two + `,{"comment":1}`, "text"},
	} {
		got, question, err := fixerAnswer([]byte(`{"replies":[`+c.replies+`],"question":" Which? "}`), c.open)
		if c.wrong != "" {
			if err == nil || !strings.Contains(err.Error(), "the fixer's answer cannot be used") || !strings.Contains(err.Error(), c.wrong) {
				t.Errorf("%s: %q, %v, want an error about %q", name, got, err, c.wrong)
			}
			continue
		}
		if want := []string{"Added a test.", "It is right on Mondays too."}[:len(c.open)]; err != nil || !slices.Equal(got, want) || question != "Which?" {
			t.Errorf("%s: %q, %q, %v, want %q", name, got, question, err, want)
		}
	}
}
