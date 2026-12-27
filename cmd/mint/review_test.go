package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// reviewRun starts mint review in dir with a stand-in browser, passes the
// address the browser is given to visit, then stops it as Ctrl-C does and
// returns its stdout and exit code.
//
//	mint review ──► serves ──► opens browser(URL) ──► visit(URL) ──► stop ──► exit
func reviewRun(t *testing.T, dir string, browserErr error, visit func(address string), args ...string) (string, int) {
	t.Helper()
	opened := make(chan string, 1)
	old := openBrowser
	openBrowser = func(address string) error { opened <- address; return browserErr }
	defer func() { openBrowser = old }()

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	var out, errb bytes.Buffer
	exit := make(chan int, 1)
	go func() { exit <- run(ctx, append([]string{"review", "-C", dir}, args...), nil, &out, &errb) }()
	select {
	case address := <-opened:
		visit(address)
	case code := <-exit:
		t.Fatalf("mint review ended before opening the browser: exit %d: %s", code, errb.String())
	}
	stop()
	select {
	case code := <-exit:
		return out.String(), code
	case <-time.After(20 * time.Second):
		t.Fatal("mint review did not stop")
	}
	return "", 0
}

// TestReview: mint review serves on localhost and opens the browser at an
// address that signs it in and shows the PR list; it stops cleanly. When
// no browser opens, the printed address still works
// (R-UI-04, R-UI-05, R-CLI-09).
func TestReview(t *testing.T) {
	eval.Rule(t, "E-API-03")
	eval.Backends(t, "E-UI-01", "E-CLI-01")
	dir := eval.Repo(t, "Alice")
	mint(t, dir, "init")

	showsList := func(address string) {
		t.Helper()
		u, err := url.Parse(address)
		if err != nil || u.Hostname() != "127.0.0.1" || len(u.Query().Get("token")) < 32 {
			t.Errorf("opened %q (%v), want 127.0.0.1 with a long token", address, err)
			return
		}
		jar, _ := cookiejar.New(nil)
		resp, err := (&http.Client{Jar: jar}).Get(address)
		if err != nil {
			t.Error(err)
			return
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "Needs human review") || resp.Request.URL.RawQuery != "" {
			t.Errorf("GET %s: status %d, ended at %s:\n%s", address, resp.StatusCode, resp.Request.URL, body)
		}
	}

	var address string
	out, code := reviewRun(t, dir, nil, func(a string) { address = a; showsList(a) })
	if code != 0 || !strings.Contains(out, address) {
		t.Errorf("exit %d, stdout %q, want 0 and the address %s", code, out, address)
	}
	if _, err := http.Get(address); err == nil {
		t.Error("still serving after it stopped")
	}

	out, code = reviewRun(t, dir, errors.New("no browser here"), showsList, "--json")
	eval.ValidateJSON(t, "review", []byte(out))
	var got struct{ URL string }
	if err := json.Unmarshal([]byte(out), &got); err != nil || code != 0 || got.URL == address {
		t.Errorf("second run: exit %d, %q (%v), want 0 and a new address", code, out, err)
	}
	if _, errOut, code := mint(t, dir, "review", "extra"); code != 2 || !strings.Contains(errOut, "no arguments") {
		t.Errorf("mint review extra: exit %d, %s", code, errOut)
	}
}
