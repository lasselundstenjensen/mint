package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

const (
	token = "test-token"
	host  = "127.0.0.1:7777"
)

// fixture makes a repository with mint set up and one open PR from
// feat/x, and returns the server's handler and the PR.
//
//	main:   init ── setup
//	                  \
//	feat/x:            x        PR "feat: x" (open)
func fixture(t *testing.T) (http.Handler, *api.PR) {
	t.Helper()
	ctx := context.Background()
	dir := eval.Repo(t, "Alice")
	if _, err := api.Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	eval.Git(t, dir, "checkout", "-q", "-b", "feat/x")
	eval.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "feat: x")
	svc, err := api.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	pr, err := svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: x"})
	if err != nil {
		t.Fatal(err)
	}
	return Handler(svc, token, host), pr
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
// Host (ADR 0007). The token in the URL is swapped for a cookie.
//
//	request                               status
//	no token                              401
//	wrong token                           401
//	right token, Host evil.example:7777   403   (DNS rebinding)
//	right token, own Host                 200
//	/?token=<token>                       303 to /, sets the cookie
//	cookie only                           200
func TestAccess(t *testing.T) {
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
	eval.Rule(t, "E-API-02")
	h, pr := fixture(t)
	var list []api.PRSummary
	decode(t, get(t, h, "/api/v1/prs", host, token), http.StatusOK, &list)
	if len(list) != 1 || list[0].ID != pr.ID {
		t.Errorf("list = %+v, want the one PR", list)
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
