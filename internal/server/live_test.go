package server

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// TestLivePages: every page listens to the event stream and has one part
// that is fetched again when a PR changes. Nothing half-written is lost
// (R-ARCH-08): the review form is never in that part, and HTMX keeps the
// reply boxes that are (hx-preserve).
//
//	page           fetched again            left alone
//	/?show=others  filters and list         -
//	/prs/<id>      everything but the form  review form, reply boxes
//	.../diff       title, state, revision   diff, comment boxes, review form
func TestLivePages(t *testing.T) {
	t.Parallel()
	h, id := reviewedPR(t)
	for _, c := range []struct{ path, source, live string }{
		{"/?show=others", "/?show=others", "Other open"},
		{"/prs/" + id, "/prs/" + id, "Please rename it."},
		{"/prs/" + id + "/diff", "/prs/" + id, "revision 2"},
	} {
		page := get(t, h, c.path, host, token).Body.String()
		if !strings.Contains(page, `sse-connect="/api/v1/events"`) {
			t.Errorf("%s does not listen to events", c.path)
		}
		parts := regexp.MustCompile(`(?s)<live-part [^\n]*>\n(.*?)</live-part>`).FindAllStringSubmatch(page, -1)
		if len(parts) != 1 {
			t.Errorf("%s has %d live parts, want 1", c.path, len(parts))
			continue
		}
		if !strings.Contains(page, `hx-get="`+c.source+`"`) {
			t.Errorf("%s does not fetch %s again", c.path, c.source)
		}
		replaced := regexp.MustCompile(`(?s)<details [^>]*hx-preserve.*?</details>`).ReplaceAllString(parts[0][1], "")
		if !strings.Contains(replaced, c.live) || strings.Contains(replaced, "<textarea") || strings.Contains(replaced, `class="review"`) {
			t.Errorf("%s: live part is\n%s", c.path, parts[0][1])
		}
		for _, src := range regexp.MustCompile(`<script src="([^"]+)"`).FindAllStringSubmatch(page, -1) {
			if rec := get(t, h, src[1], host, token); rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript") {
				t.Errorf("%s: %d %s", src[1], rec.Code, rec.Header().Get("Content-Type"))
			}
		}
	}
}
