package server

import (
	"net/http"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestTraceAndVerifyRoutes lands a PR, then asks where commits came from
// and which ones bypassed review (R-MRG-04, R-MRG-05).
//
//	main:  mint init's commits ── the landed commit
//
//	/commits/<landed>/pr                         200  the PR and its approver
//	/commits/<before it>/pr                      404  mint did not land it
//	/commits/nope/pr, --all/pr                   404
//	/verification?branch=main                    200  flags mint init's commits only
//	/verification?branch=main&since=<before it>  200  flags none
//	/verification?branch=nope                    404
//	/verification                                400  no branch
func TestTraceAndVerifyRoutes(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-API-02")
	h, pr := fixture(t)
	path := "/api/v1/prs/" + pr.ID
	for _, change := range []struct{ route, body string }{{"/reviews", `{"verdict":"approve"}`}, {"/land", `{}`}} {
		if rec := post(t, h, path+change.route, change.body); rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", change.route, rec.Code, rec.Body)
		}
	}
	var landed api.PR
	decode(t, get(t, h, path, host, token), http.StatusOK, &landed)
	before, commit := landed.Landing.From, landed.Landing.To

	var traced api.PR
	decode(t, get(t, h, "/api/v1/commits/"+commit+"/pr", host, token), http.StatusOK, &traced)
	if traced.ID != pr.ID || traced.Landing == nil || len(traced.Landing.Approvers) != 1 {
		t.Errorf("traced to %+v", traced)
	}

	var all, since api.Verification
	decode(t, get(t, h, "/api/v1/verification?branch=main", host, token), http.StatusOK, &all)
	if all.Checked < 2 || len(all.Flagged) != all.Checked-1 || all.Flagged[len(all.Flagged)-1].Commit != before {
		t.Errorf("whole branch: %+v", all)
	}
	decode(t, get(t, h, "/api/v1/verification?branch=main&since="+before, host, token), http.StatusOK, &since)
	if since.Checked != 1 || len(since.Flagged) != 0 {
		t.Errorf("since the landing: %+v", since)
	}

	for route, status := range map[string]int{
		"/commits/" + before + "/pr": http.StatusNotFound,
		"/commits/nope/pr":           http.StatusNotFound,
		"/commits/--all/pr":          http.StatusNotFound,
		"/verification?branch=nope":  http.StatusNotFound,
		"/verification?branch=--all": http.StatusNotFound,
		"/verification":              http.StatusBadRequest,
	} {
		if rec := get(t, h, "/api/v1"+route, host, token); rec.Code != status {
			t.Errorf("%s: status %d, want %d: %s", route, rec.Code, status, rec.Body)
		}
	}
}
