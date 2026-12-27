package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestThreads answers, resolves and reopens a line comment's thread. The
// fixture's git identity does all of it (R-ARCH-04):
//
//	request                      status   replies   resolved
//	--------------------------   ------   -------   --------
//	reply "It greets the user"    200        1        no
//	resolve                       200        1        yes
//	resolve again                 422        1        yes
//	reopen                        200        1        no
//	comment 2 of 1                404        1        no
//	unknown action                422        1        no
//	resolve with a body           422        1        no
//	unknown field                 400        1        no
func TestThreads(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-API-02")
	h, pr := fixture(t)
	path := "/api/v1/prs/" + pr.ID
	rec := post(t, h, path+"/reviews", `{"verdict":"comment","comments":[{"path":"a.txt","start_line":1,"body":"Why?"}]}`)
	var got api.PR
	decode(t, rec, http.StatusOK, &got)
	review := got.Reviews[0].ID

	steps := []struct {
		body     string
		status   int
		replies  int
		resolved bool
	}{
		{`{"review":"REVIEW","comment":1,"action":"reply","body":"It greets the user."}`, 200, 1, false},
		{`{"review":"REVIEW","comment":1,"action":"resolve"}`, 200, 1, true},
		{`{"review":"REVIEW","comment":1,"action":"resolve"}`, 422, 1, true},
		{`{"review":"REVIEW","comment":1,"action":"reopen"}`, 200, 1, false},
		{`{"review":"REVIEW","comment":2,"action":"resolve"}`, 404, 1, false},
		{`{"review":"REVIEW","comment":1,"action":"shout"}`, 422, 1, false},
		{`{"review":"REVIEW","comment":1,"action":"resolve","body":"Lost?"}`, 422, 1, false},
		{`{"review":"REVIEW","comment":1,"action":"resolve","why":"x"}`, 400, 1, false},
	}
	for _, s := range steps {
		if rec := post(t, h, path+"/threads", strings.Replace(s.body, "REVIEW", review, 1)); rec.Code != s.status {
			t.Errorf("%s: status %d, want %d: %s", s.body, rec.Code, s.status, rec.Body)
		}
		got = api.PR{} // so that nothing is left over from the last step
		decode(t, get(t, h, path, host, token), http.StatusOK, &got)
		c := got.Reviews[0].Comments[0]
		if len(c.Replies) != s.replies || (c.ResolvedBy != nil) != s.resolved {
			t.Errorf("after %s: %+v", s.body, c)
		}
	}
	if r := got.Reviews[0].Comments[0].Replies[0]; r.Body != "It greets the user." || r.Author.Name != "Bob" {
		t.Errorf("reply: %+v", r)
	}

	var timeline []string
	for _, e := range got.Timeline[2:] {
		timeline = append(timeline, e.Summary)
	}
	want := "replied to line comment 1 of review " + review + "\n" +
		"resolved line comment 1 of review " + review + "\n" +
		"reopened line comment 1 of review " + review
	if strings.Join(timeline, "\n") != want {
		t.Errorf("timeline:\n%s\nwant:\n%s", strings.Join(timeline, "\n"), want)
	}
}

// TestThreadsOnPage answers, resolves and reopens Bob's comment on a.txt
// from the PR's page. HTMX puts the answer's live part in place of the
// one on the page. See reviewedPR for the PR.
//
//	form sent                  status   the thread then shows
//	------------------------   ------   ------------------------------------
//	(none)                              Reply, Resolve
//	reply "One per idea."       200     the reply, Reply, Resolve
//	resolve                     200     "resolved by Bob", Reply, Reopen
//	resolve again               422     why it was refused, Reply, Reopen
//	reopen                      200     Reply, Resolve
//	reply on the closed PR      422     why it was refused, no buttons
func TestThreadsOnPage(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-UI-02")
	svc, h, id := reviewedPRService(t)
	thread := func(page string) string {
		_, after, _ := strings.Cut(text(page), "Why two lines?")
		thread, _, _ := strings.Cut(after, "Your review of revision")
		return strings.TrimSpace(thread)
	}
	pr, err := svc.GetPR(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	review := pr.Reviews[len(pr.Reviews)-1].ID
	send := func(action, body string, status int) string {
		t.Helper()
		rec := postForm(h, "/prs/"+id+"/threads", url.Values{"review": {review}, "comment": {"1"}, "action": {action}, "body": {body}})
		if rec.Code != status {
			t.Fatalf("%s: status %d, want %d: %s", action, rec.Code, status, rec.Body)
		}
		return thread(rec.Body.String())
	}
	check := func(step, got string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: the thread does not show %q: %s", step, w, got)
			}
		}
	}

	page := get(t, h, "/prs/"+id, host, token).Body.String()
	check("before", thread(page), "Reply", "Resolve")
	// Each form names the part of the answer to take itself: a refresh may
	// take the form off the page before its answer arrives.
	if n := strings.Count(page, `/threads" hx-select="live-part > *">`); n != 2 {
		t.Errorf("%d thread forms take only the live part, want 2", n)
	}
	check("reply", send("reply", "One per idea.\r\nTwo ideas.", 200), "Bob", "One per idea. Two ideas.", "Resolve")
	check("resolve", send("resolve", "", 200), "Resolved by Bob", "Reopen")
	check("resolve again", send("resolve", "", 422), "the thread is already resolved", "Reopen")
	if got := send("reopen", "", 200); strings.Contains(got, "Resolved by") {
		t.Errorf("reopened: %s", got)
	}

	if _, err := svc.ActOnPR(t.Context(), id, "close", ""); err != nil {
		t.Fatal(err)
	}
	got := send("reply", "Too late.", 422)
	check("closed", got, "is closed")
	if strings.Contains(got, "Resolve") || strings.Contains(got, "Reply") {
		t.Errorf("a closed PR still offers buttons: %s", got)
	}
	if rec := postForm(h, "/prs/"+id+"/threads", url.Values{"review": {review}, "comment": {"x"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("comment x: status %d", rec.Code)
	}
}
