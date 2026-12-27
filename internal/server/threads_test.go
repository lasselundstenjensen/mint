package server

import (
	"net/http"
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
