package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

const (
	token = "test-token"
	host  = "127.0.0.1:7777"
)

// fixture makes a repository with mint set up and one open PR by Alice
// from feat/x, and returns the server's handler and the PR. Bob is the
// git identity afterwards, so the server acts as Bob.
//
//	main:   init ── setup
//	                  \
//	feat/x:            x (a.txt)    PR "feat: x" (open)
func fixture(t *testing.T) (http.Handler, *api.PR) {
	t.Helper()
	svc, pr := openPR(t)
	return Handler(svc, token, host), pr
}

// openPR makes the repository and PR of fixture and returns the service.
func openPR(t *testing.T) (*api.Service, *api.PR) {
	t.Helper()
	ctx := context.Background()
	dir := eval.Repo(t, "Alice")
	if _, err := api.Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	eval.Git(t, dir, "checkout", "-q", "-b", "feat/x")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	eval.Git(t, dir, "add", "a.txt")
	eval.Git(t, dir, "commit", "-q", "-m", "feat: x")
	defer eval.Identity(t, dir, "Bob")
	svc, err := api.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	pr, err := svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: x"})
	if err != nil {
		t.Fatal(err)
	}
	return svc, pr
}

// post sends body as JSON with the run's token and own Host, and checks
// an API response against openapi.yaml.
func post(t *testing.T, h http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Host = host
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	validate(t, req, rec)
	return rec
}

// get sends a GET with the given Host and token header (none if empty),
// and checks an API response against openapi.yaml.
func get(t *testing.T, h http.Handler, path, hostHeader, bearer string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Host = hostHeader
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	validate(t, req, rec)
	return rec
}

// TestAccess: every request needs the run's token and the server's own
// Host (ADR 0008). The token in the URL is swapped for a cookie.
//
//	request                               status
//	no token                              401
//	wrong token                           401
//	right token, Host evil.example:7777   403   (DNS rebinding)
//	right token, own Host                 200
//	/?token=<token>                       303 to /, sets the cookie
//	cookie only                           200
func TestAccess(t *testing.T) {
	t.Parallel()
	h, _ := fixture(t)
	for _, c := range []struct {
		name, host, bearer string
		want               int
	}{
		{"no token", host, "", http.StatusUnauthorized},
		{"wrong token", host, "nope", http.StatusUnauthorized},
		{"foreign host", "evil.example:7777", token, http.StatusForbidden},
		{"ok", host, token, http.StatusOK},
	} {
		if got := get(t, h, "/api/v1/prs", c.host, c.bearer).Code; got != c.want {
			t.Errorf("%s: status %d, want %d", c.name, got, c.want)
		}
	}

	rec := get(t, h, "/?token="+token, host, "")
	cookies := rec.Result().Cookies()
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" || len(cookies) != 1 ||
		cookies[0].Value != token || cookies[0].SameSite != http.SameSiteStrictMode || !cookies[0].HttpOnly {
		t.Fatalf("token in URL: status %d, location %q, cookies %v", rec.Code, rec.Header().Get("Location"), cookies)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/prs", nil)
	req.Host = host
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("with the cookie: status %d", rec.Code)
	}
}

// TestPRs: the PR list and detail are the service API's results as JSON,
// matching openapi.yaml; an unknown PR is 404 with the error as JSON
// (R-ARCH-05, E-API-02).
//
//	GET /api/v1/prs          200  [PRSummary]  the open PR
//	GET /api/v1/prs/<id>     200  PR           its detail
//	GET /api/v1/prs/ZZZZ     404  {"error": …}
func TestPRs(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-API-02")
	h, pr := fixture(t)
	var list []api.PRSummary
	decode(t, get(t, h, "/api/v1/prs", host, token), http.StatusOK, &list)
	if len(list) != 1 || list[0].ID != pr.ID || !list[0].NeedsHumanReview {
		t.Errorf("list = %+v, want the one PR, needing human review", list)
	}
	var one api.PR
	decode(t, get(t, h, "/api/v1/prs/"+pr.ID, host, token), http.StatusOK, &one)
	if one.ID != pr.ID || one.Title != "feat: x" {
		t.Errorf("detail = %+v", one)
	}
	var e struct{ Error string }
	decode(t, get(t, h, "/api/v1/prs/ZZZZZZZZ", host, token), http.StatusNotFound, &e)
	if e.Error == "" {
		t.Error("404 without an error message")
	}
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, status int, v any) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d, want %d: %s", rec.Code, status, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("content type %q", ct)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatal(err)
	}
}

// TestDiffs: a revision's diff and the interdiff of two revisions are
// the service API's results; a bad revision number is 400 (R-PR-05).
//
//	GET /api/v1/prs/<id>/diff                    200  a.txt added
//	GET /api/v1/prs/<id>/diff?revision=x         400
//	GET /api/v1/prs/<id>/interdiff?from=1&to=1   200  no files
func TestDiffs(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-API-02")
	h, pr := fixture(t)
	var d api.Diff
	decode(t, get(t, h, "/api/v1/prs/"+pr.ID+"/diff", host, token), http.StatusOK, &d)
	if len(d.Files) != 1 || d.Files[0].Path != "a.txt" || d.Files[0].Status != "added" {
		t.Errorf("diff files = %+v", d.Files)
	}
	var e struct{ Error string }
	decode(t, get(t, h, "/api/v1/prs/"+pr.ID+"/diff?revision=x", host, token), http.StatusBadRequest, &e)
	decode(t, get(t, h, "/api/v1/prs/"+pr.ID+"/interdiff?from=1&to=1", host, token), http.StatusOK, &d)
	if len(d.Files) != 0 {
		t.Errorf("interdiff of a revision with itself = %+v", d.Files)
	}
}

// TestSubmitReview: a review posted to the API is recorded as the git
// identity's review of the current revision, like through the service
// API; a review mint's rules refuse is 422 and bad JSON is 400 (R-UI-06).
//
//	POST .../reviews {"verdict":"approve"}            200  approved by Bob
//	POST .../reviews {"verdict":"request-changes"}    422  needs a body
//	POST .../reviews {                                400
func TestSubmitReview(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-API-02")
	h, pr := fixture(t)
	path := "/api/v1/prs/" + pr.ID + "/reviews"
	var e struct{ Error string }
	decode(t, post(t, h, path, `{"verdict":"request-changes"}`), http.StatusUnprocessableEntity, &e)
	decode(t, post(t, h, path, `{`), http.StatusBadRequest, &e)
	var got api.PR
	decode(t, post(t, h, path, `{"verdict":"approve","body":"looks good"}`), http.StatusOK, &got)
	if got.State != "approved" || len(got.Reviews) != 1 || got.Reviews[0].Reviewer.Name != "Bob" || got.Reviews[0].Body != "looks good" {
		t.Errorf("after the review: state %s, reviews %+v", got.State, got.Reviews)
	}
}
