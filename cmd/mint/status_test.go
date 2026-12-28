package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestStatusSyncs: mint status syncs before it counts and says when that
// last worked; without the remote it still counts, soon (ADR 0009).
//
//	remote            issues counted   says
//	---------------   --------------   ------------------------------
//	none              own              no remote to sync with
//	has Bob's issue   own and Bob's    synced now
//	gone              as before        synced earlier, and the problem
//	never answers     as before        the same, within seconds
func TestStatusSyncs(t *testing.T) {
	eval.Backends(t, "E-CLI-05")
	alice, remote, bob := eval.Repo(t, "Alice"), t.TempDir(), t.TempDir()
	mint(t, alice, "init")
	mint(t, alice, "add", "fix: one")
	type report struct {
		Issues struct{ Open int }
		Sync   struct {
			Remote, Problem string
			LastSuccess     *time.Time `json:"last_success"`
		}
	}
	status := func(dir string) (got report, text string) {
		t.Helper()
		out, _, _ := mint(t, dir, "status", "--json")
		eval.ValidateJSON(t, "status", []byte(out))
		mintJSON(t, dir, &got, "status")
		text, _, code := mint(t, dir, "status")
		if code != 0 {
			t.Errorf("mint status: exit %d", code)
		}
		return got, text
	}

	got, text := status(alice)
	if got.Issues.Open != 1 || got.Sync.Remote != "" || got.Sync.LastSuccess != nil || !strings.Contains(text, "no remote to sync with") {
		t.Errorf("no remote: %+v\n%s", got, text)
	}

	eval.Git(t, remote, "init", "-q", "--bare", "-b", "main")
	eval.Git(t, alice, "remote", "add", "origin", remote)
	eval.Git(t, alice, "push", "-q", "origin", "main")
	eval.Git(t, bob, "clone", "-q", "--no-local", remote, ".")
	eval.Identity(t, bob, "Bob")
	mint(t, bob, "init")
	mint(t, bob, "add", "fix: two")
	status(bob) // sends Bob's issue
	got, text = status(alice)
	if got.Issues.Open != 2 || got.Sync.Remote != "origin" || got.Sync.LastSuccess == nil || got.Sync.Problem != "" ||
		!strings.Contains(text, "Synced: "+got.Sync.LastSuccess.Local().Format("2 Jan 2006")) {
		t.Fatalf("with Bob's issue: %+v\n%s", got, text)
	}
	last := *got.Sync.LastSuccess

	end := make(chan struct{})
	hanging := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-end }))
	defer hanging.Close()
	defer close(end)
	for name, url := range map[string]string{"gone": filepath.Join(t.TempDir(), "nowhere"), "never answers": hanging.URL + "/repo.git"} {
		eval.Git(t, alice, "remote", "set-url", "origin", url)
		start := time.Now()
		text, _, code := mint(t, alice, "status")
		if took := time.Since(start); code != 0 || took > 10*time.Second || !strings.Contains(text, "Issues: 2 open") ||
			!strings.Contains(text, "Synced: "+last.Local().Format("2 Jan 2006 15:04")) || !strings.Contains(text, "Sync problem: ") || strings.Contains(text, "--refmap") {
			t.Errorf("remote %s: exit %d after %v\n%s", name, code, took, text)
		}
	}
}
