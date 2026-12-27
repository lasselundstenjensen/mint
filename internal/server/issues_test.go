package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestIssues adds an issue over HTTP and changes everything about it, as
// Bob (R-ARCH-04). The fixture's PR is there to link to.
//
//	POST /api/v1/issues/<id>...                 status   the issue then
//	-----------------------------------------   ------   -----------------------
//	/edit       new title and body               200     has them
//	/edit       title only                       400     keeps its body
//	/labels     factory                          200     has the label
//	/labels     a label not in labels.yaml       422
//	/assignees  bob@example.com                  200     is Bob's
//	/comments   "On it."                         200     has the comment
//	/links      the PR                           200     is linked; in progress
//	/labels     factory, remove                  200     has no labels
//	/assignees  bob@example.com, remove          200     is nobody's
//	/state      closed                           200     is closed
//	/state      closed                           422
func TestIssues(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-API-02")
	h, pr := fixture(t)
	var is api.Issue
	decode(t, post(t, h, "/api/v1/issues", `{"title":"Greet the user","body":"Say hi."}`), http.StatusOK, &is)
	path := "/api/v1/issues/" + is.ID

	steps := []struct {
		route, body string
		status      int
		want        string // see describe
	}{
		{"/edit", `{"title":"Greet users","body":"Say hello."}`, 200, "Greet users: Say hello. open [] [] 0 0"},
		{"/edit", `{"title":"Greet"}`, 400, "Greet users: Say hello. open [] [] 0 0"},
		{"/labels", `{"label":"factory"}`, 200, "Greet users: Say hello. open [factory] [] 0 0"},
		{"/labels", `{"label":"nonsense"}`, 422, "Greet users: Say hello. open [factory] [] 0 0"},
		{"/assignees", `{"email":"bob@example.com"}`, 200, "Greet users: Say hello. open [factory] [bob@example.com] 0 0"},
		{"/comments", `{"body":"On it."}`, 200, "Greet users: Say hello. open [factory] [bob@example.com] 1 0"},
		{"/links", `{"pr":"` + pr.ID + `"}`, 200, "Greet users: Say hello. open [factory] [bob@example.com] 1 1"},
		{"/labels", `{"label":"factory","remove":true}`, 200, "Greet users: Say hello. open [] [bob@example.com] 1 1"},
		{"/assignees", `{"email":"bob@example.com","remove":true}`, 200, "Greet users: Say hello. open [] [] 1 1"},
		{"/state", `{"state":"closed"}`, 200, "Greet users: Say hello. closed [] [] 1 1"},
		{"/state", `{"state":"closed"}`, 422, "Greet users: Say hello. closed [] [] 1 1"},
	}
	describe := func(is api.Issue) string {
		return fmt.Sprintf("%s: %s %s %v %v %d %d", is.Title, is.Body, is.State, is.Labels, is.Assignees, len(is.Comments), len(is.Links))
	}
	for _, s := range steps {
		if rec := post(t, h, path+s.route, s.body); rec.Code != s.status {
			t.Errorf("%s %s: status %d, want %d: %s", s.route, s.body, rec.Code, s.status, rec.Body)
		}
		var got api.Issue
		decode(t, get(t, h, path, host, token), http.StatusOK, &got)
		if describe(got) != s.want {
			t.Errorf("after %s %s:\n got %s\nwant %s", s.route, s.body, describe(got), s.want)
		}
		if s.route == "/links" {
			var st api.Status
			decode(t, get(t, h, "/api/v1/status", host, token), http.StatusOK, &st)
			if st.Issues.InProgress != 1 || st.PRs.Open != 1 {
				t.Errorf("status: %+v", st)
			}
		}
	}
}

// TestIssueLists: the list is filtered by state and label, and the label
// options are those of .mint/labels.yaml. An ID that fits several issues
// is the caller's mistake (422), as is one that fits none (404).
//
//	issues: "One" (factory), "Two"
//
//	GET /api/v1/issues                  One, Two
//	GET /api/v1/issues?label=factory    One
//	GET /api/v1/issues?state=closed     (none)
//	GET /api/v1/issues/0                422   every ID starts with 0
//	GET /api/v1/issues/nope             404
//	GET /api/v1/labels                  factory, ...
func TestIssueLists(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-API-02")
	h, _ := fixture(t)
	var one, two api.Issue
	decode(t, post(t, h, "/api/v1/issues", `{"title":"One"}`), http.StatusOK, &one)
	decode(t, post(t, h, "/api/v1/issues", `{"title":"Two"}`), http.StatusOK, &two)
	decode(t, post(t, h, "/api/v1/issues/"+one.ID+"/labels", `{"label":"factory"}`), http.StatusOK, &one)

	for query, want := range map[string]string{"": "One Two", "?label=factory": "One", "?state=closed": ""} {
		var list []api.IssueSummary
		decode(t, get(t, h, "/api/v1/issues"+query, host, token), http.StatusOK, &list)
		var titles []string
		for _, is := range list {
			titles = append(titles, is.Title)
		}
		if got := strings.Join(titles, " "); got != want {
			t.Errorf("issues%s: %q, want %q", query, got, want)
		}
	}
	for id, want := range map[string]int{"0": http.StatusUnprocessableEntity, "nope": http.StatusNotFound} {
		if rec := get(t, h, "/api/v1/issues/"+id, host, token); rec.Code != want {
			t.Errorf("issue %s: status %d, want %d: %s", id, rec.Code, want, rec.Body)
		}
	}
	var labels []api.LabelOption
	decode(t, get(t, h, "/api/v1/labels", host, token), http.StatusOK, &labels)
	if len(labels) == 0 || labels[0].Name != "factory" || !labels[0].BuiltIn {
		t.Errorf("labels: %+v", labels)
	}
}
