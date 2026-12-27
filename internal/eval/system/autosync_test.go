package system

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestAutoSyncPicksRemote: AutoSync uses origin, or the only remote
// (ADR 0009).
//
//	remotes            syncs with
//	----------------   ----------
//	none               nothing
//	hub                hub
//	hub, other         nothing: which one is a guess
//	hub, other, origin origin
func TestAutoSyncPicksRemote(t *testing.T) {
	t.Parallel()
	dir := eval.Repo(t, "Alice")
	must[*api.InitResult](t)(api.Init(ctx, dir))
	svc := must[*api.Service](t)(api.Open(ctx, dir))
	for _, step := range []struct{ add, want string }{{"", ""}, {"hub", "hub"}, {"other", ""}, {"origin", "origin"}} {
		if step.add != "" {
			remote := t.TempDir()
			eval.Git(t, remote, "init", "-q", "--bare")
			eval.Git(t, dir, "remote", "add", step.add, remote)
		}
		got := svc.AutoSync(ctx)
		if synced := got.LastSuccess != nil; got.Remote != step.want || got.Problem != "" || synced != (step.want != "") {
			t.Errorf("after adding %q: %+v, want remote %q", step.add, got, step.want)
		}
	}
}

// TestAutoSyncSharesAndSurvives: records travel between clones, and a
// remote that is gone or asks for a password is a problem to report, not
// an error (ADR 0009).
//
//	Alice adds an issue, syncs ──► remote ──► Bob syncs, sees it
//	remote gone      ──► Bob: problem, last success kept, issues still work
//	remote wants a   ──► Bob: problem, without anyone being asked
//	  password
func TestAutoSyncSharesAndSurvives(t *testing.T) {
	remote := t.TempDir()
	eval.Git(t, remote, "init", "-q", "--bare", "-b", "main")
	seed := eval.Repo(t, "Alice")
	eval.Git(t, seed, "remote", "add", "origin", remote)
	must[*api.InitResult](t)(api.Init(ctx, seed))
	eval.Git(t, seed, "push", "-q", "origin", "main")
	alice, bob := newClone(t, remote, "Alice"), newClone(t, remote, "Bob")

	issue := must[*api.Issue](t)(alice.svc.AddIssue(ctx, api.AddIssueInput{Title: "fix: it"}))
	start := time.Now().Truncate(time.Second)
	for _, c := range []*clone{alice, bob} {
		s := c.svc.AutoSync(ctx)
		if s.Problem != "" || s.LastSuccess == nil || s.LastSuccess.Before(start) {
			t.Fatalf("sync: %+v", s)
		}
	}
	must[*api.Issue](t)(bob.svc.GetIssue(ctx, issue.ID))
	last := bob.svc.AutoSync(ctx).LastSuccess

	asked := filepath.Join(t.TempDir(), "asked")
	askpass := filepath.Join(t.TempDir(), "askpass")
	if err := os.WriteFile(askpass, []byte("#!/bin/sh\ntouch '"+asked+"'\necho secret\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_ASKPASS", askpass)
	for name, url := range map[string]string{
		"gone":             filepath.Join(t.TempDir(), "nowhere"),
		"wants a password": passwordRemote(t),
	} {
		bob.git("remote", "set-url", "origin", url)
		s := bob.svc.AutoSync(ctx)
		if s.Problem == "" || s.LastSuccess == nil || !s.LastSuccess.Equal(*last) {
			t.Errorf("remote %s: %+v, want a problem and last success %v", name, s, last)
		}
		must[*api.Issue](t)(bob.svc.CommentIssue(ctx, issue.ID, "Still working.", ""))
	}
	if _, err := os.Stat(asked); err == nil {
		t.Error("git asked for a password")
	}
}

// passwordRemote is the address of an HTTP server that answers every
// request with "log in first".
func passwordRemote(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/repo.git"
}
