package server

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// clonesOfOneRemote returns two services on clones of one remote, and
// Alice's directory.
//
//	Alice ◄──► remote ◄──► Bob
func clonesOfOneRemote(t *testing.T) (alice, bob *api.Service, aliceDir string) {
	t.Helper()
	ctx := context.Background()
	aliceDir, remote, bobDir := eval.Repo(t, "Alice"), t.TempDir(), t.TempDir()
	eval.Git(t, remote, "init", "-q", "--bare", "-b", "main")
	eval.Git(t, aliceDir, "remote", "add", "origin", remote)
	open := func(dir string) *api.Service {
		if _, err := api.Init(ctx, dir); err != nil {
			t.Fatal(err)
		}
		svc, err := api.Open(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		return svc
	}
	alice = open(aliceDir)
	eval.Git(t, aliceDir, "push", "-q", "origin", "main")
	eval.Git(t, bobDir, "clone", "-q", "--no-local", remote, ".")
	eval.Identity(t, bobDir, "Bob")
	return alice, open(bobDir), aliceDir
}

// serve runs the review server as mint review does, syncing every so
// often, and returns a signed-in client, its address and a stop that waits
// for the end.
func serve(t *testing.T, svc *api.Service, every time.Duration) (client *http.Client, address string, stop func()) {
	t.Helper()
	srv, err := Listen(svc)
	if err != nil {
		t.Fatal(err)
	}
	srv.sync.every = every
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	go func() { ended <- srv.Serve(ctx) }()
	stop = func() {
		cancel()
		if err := <-ended; err != nil {
			t.Error(err)
		}
		ended <- nil // stop may be called again
	}
	t.Cleanup(stop)
	jar, _ := cookiejar.New(nil)
	client = &http.Client{Jar: jar, Timeout: 10 * time.Second}
	resp, err := client.Get(srv.URL())
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return client, "http://" + srv.listener.Addr().String(), stop
}

func addIssue(t *testing.T, svc *api.Service, title string) string {
	t.Helper()
	is, err := svc.AddIssue(context.Background(), api.AddIssueInput{Title: title})
	if err != nil {
		t.Fatal(err)
	}
	return is.ID
}

// arrives waits until svc has an issue with this title; before each look
// it calls look, if given.
func arrives(t *testing.T, svc *api.Service, title string, look func()) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if look != nil {
			look()
		}
		issues, err := svc.ListIssues(context.Background(), api.IssueFilter{})
		if err != nil {
			t.Fatal(err)
		}
		for _, is := range issues {
			if is.Title == title {
				return
			}
		}
	}
	t.Fatalf("%q never arrived", title)
}

// TestReviewSyncs: while mint review runs for Alice, records travel both
// ways without anyone asking (ADR 0009).
//
//	Bob's issue from before   ──► there after the start
//	Alice adds one over HTTP  ──► Bob gets it, long before the next tick
//	Bob adds another          ──► there after a tick
func TestReviewSyncs(t *testing.T) {
	t.Parallel()
	alice, bob, _ := clonesOfOneRemote(t)
	share := func() { bob.AutoSync(context.Background()) }
	addIssue(t, bob, "fix: before")
	share()

	client, address, stop := serve(t, alice, time.Hour)
	arrives(t, alice, "fix: before", nil)
	resp, err := client.Post(address+"/api/v1/issues", "application/json", strings.NewReader(`{"title":"fix: over http"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	arrives(t, bob, "fix: over http", share)
	stop()

	serve(t, alice, 100*time.Millisecond)
	addIssue(t, bob, "fix: later")
	share()
	arrives(t, alice, "fix: later", nil)
}

// TestReviewDoesNotWaitForSync: with a remote that never answers, pages
// and the end of mint review are as quick as ever (ADR 0009).
func TestReviewDoesNotWaitForSync(t *testing.T) {
	t.Parallel()
	alice, _, dir := clonesOfOneRemote(t)
	asked, end := make(chan struct{}, 10), make(chan struct{})
	hanging := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		asked <- struct{}{}
		<-end
	}))
	defer hanging.Close()
	defer close(end)
	eval.Git(t, dir, "remote", "set-url", "origin", hanging.URL+"/repo.git")

	client, address, stop := serve(t, alice, time.Hour)
	select {
	case <-asked: // the sync now hangs
	case <-time.After(20 * time.Second):
		t.Fatal("mint review did not sync at start")
	}
	start := time.Now()
	resp, err := client.Get(address + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	stop()
	if took := time.Since(start); resp.StatusCode != http.StatusOK || took > 8*time.Second {
		t.Errorf("status %d, page and stop took %v", resp.StatusCode, took)
	}
}

// TestPagesShowSync: the bottom of every page fetches /sync, which says
// when records were last shared and what went wrong (ADR 0009).
//
//	no sync has ended yet    nothing
//	no remote                "No remote to sync with"
//	synced                   "Last synced" and when
//	remote gone              "Could not sync", why, and when it last worked
func TestPagesShowSync(t *testing.T) {
	t.Parallel()
	h, id := reviewedPR(t)
	for _, path := range []string{"/", "/prs/" + id, "/prs/" + id + "/diff"} {
		if page := get(t, h, path, host, token).Body.String(); !strings.Contains(page, `hx-get="/sync"`) {
			t.Errorf("%s does not show the sync", path)
		}
	}

	at := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	const when = `datetime="2026-12-27T12:00:00Z"`
	for _, c := range []struct {
		state     *api.SyncState
		has, lack string
	}{
		{nil, "", "sync"},
		{&api.SyncState{}, "No remote to sync with", "Could not"},
		{&api.SyncState{Remote: "origin", LastSuccess: &at}, when, "Could not"},
		{&api.SyncState{Remote: "origin", LastSuccess: &at, Problem: "no <network>\ngit details"}, "Could not sync: no &lt;network&gt;", "git details"},
		{&api.SyncState{Remote: "origin", LastSuccess: &at, Problem: "gone"}, when, "yet"},
		{&api.SyncState{Remote: "origin", Problem: "gone"}, "Not synced with other clones yet", "Last synced"},
	} {
		sync := newSyncer(nil)
		sync.last.Store(c.state)
		rec := get(t, guard(handlers(nil, sync), token, host), "/sync", host, token)
		if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, c.has) || strings.Contains(body, c.lack) {
			t.Errorf("%+v: status %d\n%s\nwant %q, not %q", c.state, rec.Code, body, c.has, c.lack)
		}
	}
}
