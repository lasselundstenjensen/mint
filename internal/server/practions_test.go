package server

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestPRActions takes the fixture's PR through its life over HTTP
// (R-ARCH-04), as Bob:
//
//	POST /api/v1/prs/<id>...                          status   then the PR is
//	-----------------------------------------------   ------   ------------------
//	/state       {"action":"draft"}                    200     draft
//	/state       {"action":"draft"}                    422     draft
//	/state       {"action":"ready"}                    200     open
//	/revisions   {}                (nothing new)       422     open
//	/reviews     request-changes                       200     changes-requested
//	/amendments  retract that review                   200     open
//	/amendments  a review that does not exist          404     open
//	/checks      "unit" passed on the head             200     open
//	/checks      "unit" passed on another commit       422     open
//	/land        {}                (not approved)      422     open
//	/reviews     approve                               200     approved
//	/land        {}                                    200     merged
func TestPRActions(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-API-02")
	h, pr := fixture(t)
	path := "/api/v1/prs/" + pr.ID
	head := pr.Revisions[0].Head
	review := "" // the latest one
	steps := []struct {
		route, body string
		status      int
		state       string
	}{
		{"/state", `{"action":"draft"}`, 200, "draft"},
		{"/state", `{"action":"draft"}`, 422, "draft"},
		{"/state", `{"action":"ready"}`, 200, "open"},
		{"/revisions", `{}`, 422, "open"},
		{"/reviews", `{"verdict":"request-changes","body":"No."}`, 200, "changes-requested"},
		{"/amendments", `{"review":"REVIEW","retract":true}`, 200, "open"},
		{"/amendments", `{"review":"nope","retract":true}`, 404, "open"},
		{"/checks", `{"name":"unit","status":"pass","head":"` + head + `"}`, 200, "open"},
		{"/checks", `{"name":"unit","status":"pass","head":"` + strings.Repeat("0", len(head)) + `"}`, 422, "open"},
		{"/land", `{}`, 422, "open"},
		{"/reviews", `{"verdict":"approve"}`, 200, "approved"},
		{"/land", `{}`, 200, "merged"},
	}
	for _, s := range steps {
		body := strings.Replace(s.body, "REVIEW", review, 1)
		if rec := post(t, h, path+s.route, body); rec.Code != s.status {
			t.Fatalf("%s %s: status %d, want %d: %s", s.route, body, rec.Code, s.status, rec.Body)
		}
		var got api.PR
		decode(t, get(t, h, path, host, token), http.StatusOK, &got)
		if got.State != s.state {
			t.Fatalf("after %s %s: %s, want %s", s.route, body, got.State, s.state)
		}
		if n := len(got.Reviews); n > 0 {
			review = got.Reviews[n-1].ID
		}
	}
}

// TestOpenPR opens a PR over HTTP. A branch name that does not exist is
// the caller's mistake, not a server failure:
//
//	source   target   status
//	feat/x   main      200
//	nope     main      422
//	feat/x   nope      422
func TestOpenPR(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-API-02")
	dir := eval.Repo(t, "Alice")
	if _, err := api.Init(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	eval.Git(t, dir, "branch", "feat/x")
	eval.Git(t, dir, "checkout", "-q", "feat/x")
	eval.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "feat: x")
	svc, err := api.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	h := Handler(svc, token, host)
	open := func(source, target string) string {
		return `{"title":"feat: x","source_branch":"` + source + `","target_branch":"` + target + `"}`
	}
	var got api.PR
	decode(t, post(t, h, "/api/v1/prs", open("feat/x", "main")), http.StatusOK, &got)
	if got.Title != "feat: x" || got.State != "open" || got.Author.Name != "Alice" {
		t.Errorf("opened: %+v", got)
	}
	for _, body := range []string{open("nope", "main"), open("feat/x", "nope")} {
		if rec := post(t, h, "/api/v1/prs", body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: status %d: %s", body, rec.Code, rec.Body)
		}
	}
}
