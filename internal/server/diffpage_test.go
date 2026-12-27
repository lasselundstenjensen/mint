package server

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

var diffRow = regexp.MustCompile(`(?s)<tr class="(\w+)">(.*?)</tr>`)

// TestDiffPage: the diff page shows a revision's changes since its merge
// base, or since another revision (the interdiff), line by line with old
// and new line numbers (R-UI-06, R-PR-05). See reviewedPR for the PR:
// a.txt is "one" in revision 1, and "one", "two" in revision 2.
//
//	GET /prs/<id>/diff                shows (kind, numbers, line)
//	(the current revision)            added 1 one, added 2 two
//	?to=1                             added 1 one
//	?from=1&to=2                      unchanged 1 1 one, added 2 two
//	?from=2&to=2                      "No changes"
//	?to=x                             400
//	?to=9                             404
func TestDiffPage(t *testing.T) {
	eval.Rule(t, "E-UI-02")
	t.Parallel()
	h, id := reviewedPR(t)
	path := "/prs/" + id + "/diff"
	for _, c := range []struct{ query, want string }{
		{"", "added 1 + one, added 2 + two"},
		{"?to=1", "added 1 + one"},
		{"?from=1&to=2", "unchanged 1 1 one, added 2 + two"},
		{"?from=2&to=2", ""},
	} {
		rec := get(t, h, path+c.query, host, token)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", c.query, rec.Code, rec.Body)
		}
		var rows []string
		for _, m := range diffRow.FindAllStringSubmatch(rec.Body.String(), -1) {
			rows = append(rows, m[1]+" "+strings.TrimSpace(text(m[2])))
		}
		if got := strings.Join(rows, ", "); got != c.want {
			t.Errorf("%s shows %q, want %q", c.query, got, c.want)
		}
		if none := strings.Contains(rec.Body.String(), "No changes"); none != (c.want == "") {
			t.Errorf("%s: says no changes: %v", c.query, none)
		}
	}
	for query, want := range map[string]int{"?to=x": http.StatusBadRequest, "?to=9": http.StatusNotFound} {
		if code := get(t, h, path+query, host, token).Code; code != want {
			t.Errorf("%s: status %d, want %d", query, code, want)
		}
	}
	if page := get(t, h, "/prs/"+id, host, token).Body.String(); !strings.Contains(page, `href="`+path+`"`) {
		t.Error("the PR's page does not link to its diff")
	}
}
