package server

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
)

// commentLink is where a line's number in the diff gets its comment box.
var commentLink = regexp.MustCompile(`hx-get="(/prs/[^"/]*/comment[^"]+)"`)

// TestLineComments: comments typed under lines of the diff become the
// review's line comments, as through the API; empty boxes are left out
// (R-UI-06, R-REV-02). See fixture for the PR.
//
//	diff page          the line's number asks for a comment box
//	comment box        a.txt line 1
//	form               a.txt:1 "Why?"   a.txt:1 ""
//	recorded           a.txt:1 "Why?"
func TestLineComments(t *testing.T) {
	t.Parallel()
	h, pr := fixture(t)
	page := "/prs/" + pr.ID
	link := commentLink.FindStringSubmatch(get(t, h, page+"/diff", host, token).Body.String())
	if link == nil {
		t.Fatal("no line of the diff can be commented on")
	}
	box := get(t, h, html.UnescapeString(link[1]), host, token).Body.String()
	for _, want := range []string{`name="path" value="a.txt"`, `name="line" value="1"`, `name="comment"`} {
		if !strings.Contains(box, want) {
			t.Errorf("comment box has no %s:\n%s", want, box)
		}
	}
	rec := postForm(h, page+"/reviews", url.Values{"revision": {"1"}, "verdict": {"request-changes"}, "body": {""},
		"path": {"a.txt", "a.txt"}, "line": {"1", "1"}, "comment": {"Why?", " "}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	got := reviews(t, h, pr.ID)[0].Comments
	if len(got) != 1 || got[0].Path != "a.txt" || got[0].StartLine != 1 || got[0].EndLine != 1 || got[0].Body != "Why?" {
		t.Errorf("recorded %+v", got)
	}
}

// TestCommentableDiffs: only the whole diff of the current revision takes
// a review, as its lines are the ones a comment can be anchored to. See
// reviewedPR for the PR; it is at revision 2.
//
//	from merge base to 2 (current)   boxes and form
//	from merge base to 1             neither
//	from 1 to 2                      neither
func TestCommentableDiffs(t *testing.T) {
	t.Parallel()
	h, id := reviewedPR(t)
	for query, want := range map[string]bool{"": true, "?from=0&to=2": true, "?to=1": false, "?from=1&to=2": false} {
		body := get(t, h, "/prs/"+id+"/diff"+query, host, token).Body.String()
		if boxes, form := commentLink.MatchString(body), strings.Contains(body, "Submit review"); boxes != want || form != want {
			t.Errorf("%q: boxes %v, form %v, want %v", query, boxes, form, want)
		}
	}
}

// TestRefusedLineComments: a refused review keeps its line comments. On
// the same revision they stay on their lines; after a new revision they
// move into the text, since their line numbers may no longer fit.
//
//	refused because           comment on a.txt line 1 is
//	verdict unknown           still a comment box
//	revision 1 is outdated    in the text: "a.txt line 1 in revision 1: Why?"
func TestRefusedLineComments(t *testing.T) {
	t.Parallel()
	h, id := reviewedPR(t)
	form := url.Values{"revision": {"2"}, "verdict": {"nonsense"}, "body": {"Hm."},
		"path": {"a.txt"}, "line": {"1"}, "comment": {"Why?"}}
	body := postForm(h, "/prs/"+id+"/reviews", form).Body.String()
	if !strings.Contains(body, `name="path" value="a.txt"`) || !strings.Contains(body, "Why?</textarea>") {
		t.Errorf("same revision: the comment box is gone:\n%s", body)
	}
	form.Set("revision", "1")
	form.Set("verdict", "approve")
	body = postForm(h, "/prs/"+id+"/reviews", form).Body.String()
	if strings.Contains(body, `name="path"`) || !strings.Contains(body, "Hm.\n\na.txt line 1 in revision 1: Why?</textarea>") {
		t.Errorf("outdated revision:\n%s", body)
	}
	for _, bad := range []url.Values{
		{"revision": {"2"}, "verdict": {"comment"}, "path": {"a.txt"}, "line": {"x"}, "comment": {"Why?"}},
		{"revision": {"2"}, "verdict": {"comment"}, "line": {"1"}, "comment": {"Why?"}},
	} {
		if code := postForm(h, "/prs/"+id+"/reviews", bad).Code; code != http.StatusBadRequest {
			t.Errorf("%v: status %d, want 400", bad, code)
		}
	}
}

// TestCommentBoxPath: any file name survives the way from the diff page
// to the comment box.
//
//	diff page: a b&c#d%.txt    comment?path=…    box: a b&amp;c#d%.txt
func TestCommentBoxPath(t *testing.T) {
	t.Parallel()
	const path = "a b&c#d%.txt"
	diff := api.Diff{Files: []api.DiffFile{{Path: path, Hunks: []api.DiffHunk{{Lines: []api.DiffLine{{Kind: "added", NewLine: 1}}}}}}}
	page := httptest.NewRecorder()
	render(page, httptest.NewRequest(http.MethodGet, "/", nil), "diff.html",
		map[string]any{"PR": &api.PR{PRSummary: api.PRSummary{ID: "01J00000000000000000000000"}}, "Diff": &diff, "Reviewable": true, "Form": reviewForm{}})
	link := commentLink.FindStringSubmatch(page.Body.String())
	if link == nil {
		t.Fatalf("no comment link:\n%s", page.Body)
	}
	box := httptest.NewRecorder()
	commentBox(box, httptest.NewRequest(http.MethodGet, html.UnescapeString(link[1]), nil))
	if want := `name="path" value="` + html.EscapeString(path) + `"`; !strings.Contains(box.Body.String(), want) {
		t.Errorf("%s gives no %s:\n%s", link[1], want, box.Body)
	}
}
