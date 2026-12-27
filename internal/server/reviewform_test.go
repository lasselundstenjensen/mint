package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// postForm sends a form as the browser does from the PR's page.
func postForm(h http.Handler, path string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Host = host
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// reviews are the PR's reviews, without what differs between two equal
// ones: their ID and time.
func reviews(t *testing.T, h http.Handler, id string) []api.Review {
	t.Helper()
	var pr api.PR
	decode(t, get(t, h, "/api/v1/prs/"+id, host, token), http.StatusOK, &pr)
	for i := range pr.Reviews {
		pr.Reviews[i].ID, pr.Reviews[i].At = "", time.Time{}
	}
	return pr.Reviews
}

// TestReviewForm: a verdict given on the PR's page is recorded exactly as
// one given through the API (R-UI-06).
//
//	form on the page     303 back to the page   review 1 ─┐
//	same review, JSON    200                    review 2 ─┴ equal
func TestReviewForm(t *testing.T) {
	eval.Rule(t, "E-UI-02")
	t.Parallel()
	for _, verdict := range []string{"approve", "request-changes", "comment"} {
		t.Run(verdict, func(t *testing.T) {
			h, pr := fixture(t)
			page := "/prs/" + pr.ID
			if body := get(t, h, page, host, token).Body.String(); !strings.Contains(body, `value="`+verdict+`"`) {
				t.Errorf("the page does not offer %s", verdict)
			}
			rec := postForm(h, page+"/reviews", url.Values{"revision": {"1"}, "verdict": {verdict}, "body": {"Line one.\r\nLine two."}})
			if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != page {
				t.Fatalf("status %d to %q: %s", rec.Code, rec.Header().Get("Location"), rec.Body)
			}
			if rec := post(t, h, "/api/v1/prs/"+pr.ID+"/reviews", `{"verdict":"`+verdict+`","body":"Line one.\nLine two."}`); rec.Code != http.StatusOK {
				t.Fatalf("API: %d %s", rec.Code, rec.Body)
			}
			got := reviews(t, h, pr.ID)
			if len(got) != 2 || got[0].Verdict != verdict || !reflect.DeepEqual(got[0], got[1]) {
				t.Errorf("page and API reviews differ:\n%+v", got)
			}
		})
	}
}

// TestRefusedReview: a review mint refuses shows why on the page, keeps
// what was typed, and records nothing. Reviewing a revision that is no
// longer the current one is refused, on the page and through the API, so
// nobody approves changes they have not seen. See reviewedPR for the PR;
// it is at revision 2.
//
//	revision 2, request-changes without text   422  the reason, verdict still chosen
//	revision 1, approve                        422  "now at revision 2", text kept
//	revision x                                 400
func TestRefusedReview(t *testing.T) {
	t.Parallel()
	h, id := reviewedPR(t)
	before := len(reviews(t, h, id))
	path := "/prs/" + id + "/reviews"

	rec := postForm(h, path, url.Values{"revision": {"2"}, "verdict": {"request-changes"}, "body": {""}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `role="alert"`) ||
		!strings.Contains(rec.Body.String(), `value="request-changes" checked`) {
		t.Errorf("no text: %d\n%s", rec.Code, rec.Body)
	}
	rec = postForm(h, path, url.Values{"revision": {"1"}, "verdict": {"approve"}, "body": {"Looks <good>."}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "now at revision 2") ||
		!strings.Contains(rec.Body.String(), "Looks &lt;good&gt;.</textarea>") {
		t.Errorf("old revision: %d\n%s", rec.Code, rec.Body)
	}
	if rec := post(t, h, "/api/v1/prs/"+id+"/reviews", `{"verdict":"approve","revision":1}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("old revision through the API: %d", rec.Code)
	}
	if rec := postForm(h, path, url.Values{"revision": {"x"}, "verdict": {"approve"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("revision x: %d", rec.Code)
	}
	if after := len(reviews(t, h, id)); after != before {
		t.Errorf("%d reviews recorded", after-before)
	}
}

// TestNoFormOnClosedPR: closed and landed PRs take no reviews, so their
// pages have no form.
func TestNoFormOnClosedPR(t *testing.T) {
	t.Parallel()
	h := prsFixture(t)
	links := regexp.MustCompile(`/prs/[0-9A-Z]+`).FindAllString(get(t, h, "/?show=closed", host, token).Body.String(), -1)
	if len(links) != 2 {
		t.Fatalf("links %v, want 2", links)
	}
	for _, link := range links {
		if strings.Contains(get(t, h, link, host, token).Body.String(), "<form") {
			t.Errorf("%s has a form", link)
		}
	}
}
