package server

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// reviewedPR opens a PR and reviews it over two revisions. It returns the
// server's handler and the PR's ID.
//
//	Alice     opens "feat: x"                       revision 1
//	Bob       approves                              revision 1
//	Alice     pushes a second commit                revision 2
//	reviewer  escalates a question (an agent)       revision 2
//	Bob       requests changes, comments on a.txt   revision 2
func reviewedPR(t *testing.T) (http.Handler, string) {
	t.Helper()
	_, h, id := reviewedPRService(t)
	return h, id
}

// reviewedPRService is reviewedPR, with the service behind the handler.
func reviewedPRService(t *testing.T) (*api.Service, http.Handler, string) {
	t.Helper()
	ctx := context.Background()
	dir := eval.Repo(t, "Alice")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	commit := func(content string) {
		t.Helper()
		check(os.WriteFile(filepath.Join(dir, "a.txt"), []byte(content), 0o644))
		eval.Git(t, dir, "add", "a.txt")
		eval.Git(t, dir, "commit", "-q", "-m", "feat: x")
	}
	_, err := api.Init(ctx, dir)
	check(err)
	svc, err := api.Open(ctx, dir)
	check(err)

	eval.Git(t, dir, "checkout", "-q", "-b", "feat/x")
	commit("one\n")
	pr, err := svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: x", Description: "Adds a.txt.\n\n<b>Why</b>: we need it."})
	check(err)
	eval.Identity(t, dir, "Bob")
	_, err = svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"})
	check(err)

	eval.Identity(t, dir, "Alice")
	commit("one\ntwo\n")
	_, err = svc.UpdatePR(ctx, pr.ID, "")
	check(err)
	_, err = svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "escalate", AgentName: "reviewer",
		Escalation: &api.EscalationInput{Trigger: "judgement", Question: "Is a.txt the right name?", Assessment: "It is short but vague."}})
	check(err)
	eval.Identity(t, dir, "Bob")
	_, err = svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "request-changes", Body: "Please rename it.",
		Comments: []api.CommentInput{{Path: "a.txt", StartLine: 2, Body: "Why two lines?"}}})
	check(err)
	return svc, Handler(svc, token, host), pr.ID
}

var (
	tags   = regexp.MustCompile(`<[^>]*>`)
	spaces = regexp.MustCompile(`\s+`)
)

// text is the page as a reader sees it: no tags, single spaces.
func text(page string) string {
	return spaces.ReplaceAllString(tags.ReplaceAllString(page, " "), " ")
}

// TestPRPage: a PR's page shows its description, every review with its
// verdict and comments, and the question of an open escalation (R-UI-06).
// See reviewedPR for the PR.
//
//	section      shows
//	question     "Is a.txt the right name?" and the agent's assessment
//	description  "Adds a.txt. …", markup as text
//	reviews      Bob approve, on revision 1 (not the current one)
//	             reviewer (agent) escalate, with the assessment
//	             Bob request-changes, with a.txt line 2
func TestPRPage(t *testing.T) {
	eval.Rule(t, "E-UI-02")
	t.Parallel()
	h, id := reviewedPR(t)
	rec := get(t, h, "/prs/"+id, host, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	page := text(rec.Body.String())
	last := -1
	for _, want := range []string{
		"feat: x",
		"Is a.txt the right name?",
		"It is short but vague.",
		"Adds a.txt. &lt;b&gt;Why&lt;/b&gt;: we need it.",
		"Bob approve on revision 1, not the current one",
		"reviewer (agent) escalate on revision 2",
		"Assessment: It is short but vague.",
		"Bob request-changes on revision 2",
		"Please rename it.",
		"a.txt line 2",
		"Why two lines?",
	} {
		at := strings.Index(page, want)
		if at < 0 {
			t.Errorf("page does not show %q", want)
		} else if at < last {
			t.Errorf("%q is out of order", want)
		}
		last = max(last, at)
	}
	if t.Failed() {
		t.Log(page)
	}
	if code := get(t, h, "/prs/nonsense", host, token).Code; code != http.StatusNotFound {
		t.Errorf("unknown PR: status %d", code)
	}
}

// TestResolvedEscalation: once a human approves, the escalation's
// question leaves the top of the page; its review stays in the list.
//
//	before  "Needs an answer" + question, review "escalate"
//	after                                 review "escalate"
func TestResolvedEscalation(t *testing.T) {
	t.Parallel()
	h, id := reviewedPR(t)
	const heading = "Needs an answer"
	if page := get(t, h, "/prs/"+id, host, token).Body.String(); !strings.Contains(page, heading) {
		t.Errorf("open escalation: no %q", heading)
	}
	if rec := post(t, h, "/api/v1/prs/"+id+"/reviews", `{"verdict":"approve","body":""}`); rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body)
	}
	page := get(t, h, "/prs/"+id, host, token).Body.String()
	if strings.Contains(page, heading) {
		t.Errorf("resolved escalation still under %q", heading)
	}
	if !strings.Contains(text(page), "reviewer (agent) escalate") {
		t.Error("escalate review is gone from the list")
	}
}

// TestPRPageNamesTheAgentRun: a review by an agent that mint started says
// which run wrote it, so its log can be found; others say nothing (R-AGT-03).
func TestPRPageNamesTheAgentRun(t *testing.T) {
	t.Parallel()
	alice := api.Actor{Name: "Alice", Kind: "human"}
	pr := &api.PR{ID: "01KEXAMPLE", Reviews: []api.Review{
		{Reviewer: api.Actor{Name: "reviewer", Kind: "agent"}, Verdict: "approve",
			Run: &api.AgentRun{ID: "01RUN", Version: "2", Model: "some-model", StartedBy: alice}},
		{Reviewer: alice, Verdict: "comment"},
	}}
	var page strings.Builder
	if err := pages.ExecuteTemplate(&page, "pr.html", map[string]any{"PR": pr, "Form": reviewForm{}, "Refused": refusedChange{}}); err != nil {
		t.Fatal(err)
	}
	got := text(page.String())
	if want := "Agent version 2 with some-model, started by Alice . Run 01RUN"; strings.Count(got, want) != 1 || strings.Count(got, "Agent version") != 1 {
		t.Errorf("page does not show %q once:\n%s", want, got)
	}
}
