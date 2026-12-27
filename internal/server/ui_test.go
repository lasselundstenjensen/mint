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

// prsFixture opens six PRs by Alice, each from its own branch with the
// same title, and brings each to its state as Bob.
//
//	PR               brought there by           filter
//	feat: waiting    -                          needs review
//	feat: agent-ok   agent approves             needs review
//	feat: approved   Bob approves               others
//	feat: draft      opened as a draft          others
//	feat: closed     closed                     closed
//	feat: landed     Bob approves, then landed  closed
func prsFixture(t *testing.T) http.Handler {
	t.Helper()
	ctx := context.Background()
	dir := eval.Repo(t, "Alice")
	if _, err := api.Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	svc, err := api.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, name := range []string{"waiting", "agent-ok", "approved", "draft", "closed", "landed"} {
		eval.Git(t, dir, "checkout", "-q", "-b", name, "main")
		if err := os.WriteFile(filepath.Join(dir, name+".txt"), []byte(name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		eval.Git(t, dir, "add", name+".txt")
		eval.Git(t, dir, "commit", "-q", "-m", "feat: "+name)
		pr, err := svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: " + name, SourceBranch: name, Draft: name == "draft"})
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = pr.ID
	}
	eval.Identity(t, dir, "Bob")
	do := func(_ *api.PR, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	do(svc.SubmitReview(ctx, api.ReviewInput{PR: ids["agent-ok"], Verdict: "approve", AgentName: "reviewer"}))
	do(svc.SubmitReview(ctx, api.ReviewInput{PR: ids["approved"], Verdict: "approve"}))
	do(svc.ActOnPR(ctx, ids["closed"], "close", ""))
	do(svc.SubmitReview(ctx, api.ReviewInput{PR: ids["landed"], Verdict: "approve"}))
	do(svc.Land(ctx, api.LandInput{PR: ids["landed"]}))
	return Handler(svc, token, host)
}

var titles = regexp.MustCompile(`<h2><a href="/prs/[0-9A-Z]+">feat: ([a-z-]+)</a></h2>`)

// TestPRListPage: the front page lists exactly the PRs that need human
// review, newest first, each linked to its page; the other two filters list the rest of the open
// ones, and the closed or merged ones (R-UI-05, E-UI-01). Every filter
// shows its count. See prsFixture for the PRs.
//
//	GET /                 agent-ok, waiting
//	GET /?show=others     draft, approved
//	GET /?show=closed     landed, closed
//	GET /?show=nonsense   400
func TestPRListPage(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-UI-01")
	h := prsFixture(t)
	for _, c := range []struct{ path, want string }{
		{"/", "agent-ok waiting"},
		{"/?show=others", "draft approved"},
		{"/?show=closed", "landed closed"},
	} {
		rec := get(t, h, c.path, host, token)
		if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("%s: status %d, %s", c.path, rec.Code, rec.Header().Get("Content-Type"))
		}
		var got []string
		for _, m := range titles.FindAllStringSubmatch(rec.Body.String(), -1) {
			got = append(got, m[1])
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s lists %v, want %s", c.path, got, c.want)
		}
		if n := strings.Count(rec.Body.String(), `<span class="count">2</span>`); n != 3 {
			t.Errorf("%s: %d filters show 2 PRs, want all 3", c.path, n)
		}
	}
	if code := get(t, h, "/?show=nonsense", host, token).Code; code != http.StatusBadRequest {
		t.Errorf("unknown filter: status %d", code)
	}
}

// TestPageIsInert: text from PRs is shown as text, never as markup, and
// pages may load nothing from outside the server.
//
//	title  feat: <script>alert(1)</script>
//	page   feat: &lt;script&gt;…            CSP default-src 'self'
func TestPageIsInert(t *testing.T) {
	t.Parallel()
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
	if _, err := svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: <script>alert(1)</script>"}); err != nil {
		t.Fatal(err)
	}
	rec := get(t, Handler(svc, token, host), "/", host, token)
	if body := rec.Body.String(); strings.Contains(body, "<script>") || !strings.Contains(body, "&lt;script&gt;") {
		t.Errorf("title not escaped:\n%s", body)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
		t.Errorf("Content-Security-Policy = %q", csp)
	}
}
