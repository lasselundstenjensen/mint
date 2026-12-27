package system

import (
	"fmt"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestChangeEvents: every change to a PR or issue gives exactly one event
// for that item, also when another process made it (R-ARCH-08).
//
//	since the last look             events
//	nothing                         -
//	PR opened (other process)       pr.changed
//	PR reviewed                     pr.changed
//	issue added, then commented on  issue.changed (once: one look)
//	issue linked to the PR          issue.changed (the link is the issue's record)
func TestChangeEvents(t *testing.T) {
	eval.Rule(t, "E-API-04")
	dir := eval.Repo(t, "Alice")
	if _, err := api.Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	eval.Git(t, dir, "checkout", "-q", "-b", "feat/x")
	eval.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "feat: x")
	svc := must[*api.Service](t)(api.Open(ctx, dir))
	other := must[*api.Service](t)(api.Open(ctx, dir))
	changes := must[*api.Changes](t)(svc.Changes(ctx))
	expect := func(what string, want ...string) {
		t.Helper()
		var got []string
		for _, e := range must[[]api.Event](t)(changes.Next(ctx)) {
			got = append(got, e.Type+" "+e.ID)
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: events %v, want %v", what, got, want)
		}
	}

	expect("nothing")
	pr := must[*api.PR](t)(other.OpenPR(ctx, api.OpenPRInput{Title: "feat: x"}))
	expect("PR opened", "pr.changed "+pr.ID)
	expect("nothing more")
	must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "comment", Body: "Hm."}))
	expect("PR reviewed", "pr.changed "+pr.ID)
	issue := must[*api.Issue](t)(svc.AddIssue(ctx, api.AddIssueInput{Title: "An issue"}))
	must[*api.Issue](t)(svc.CommentIssue(ctx, issue.ID, "More.", ""))
	expect("issue added and commented on", "issue.changed "+issue.ID)
	must[*api.Issue](t)(svc.LinkIssue(ctx, issue.ID, pr.ID, ""))
	expect("issue linked", "issue.changed "+issue.ID)
}
