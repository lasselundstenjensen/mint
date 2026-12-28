package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/lasselundstenjensen/mint/internal/server"
)

// coverage says which HTTP API operations serve each view and action of a
// UI, and each command of the CLI (R-ARCH-04, R-CLI-01). When an API
// operation is added, it goes in here too.
var coverage = map[string][]string{
	"issue list":         {"get /api/v1/issues"},
	"issue detail":       {"get /api/v1/issues/{id}"},
	"issue actions":      {"post /api/v1/issues", "post /api/v1/issues/{id}/edit", "post /api/v1/issues/{id}/state", "post /api/v1/issues/{id}/labels", "post /api/v1/issues/{id}/assignees", "post /api/v1/issues/{id}/comments", "post /api/v1/issues/{id}/links"},
	"PR list":            {"get /api/v1/prs"},
	"PR detail":          {"get /api/v1/prs/{id}"},
	"PR actions":         {"post /api/v1/prs", "post /api/v1/prs/{id}/state", "post /api/v1/prs/{id}/revisions", "post /api/v1/prs/{id}/checks", "post /api/v1/prs/{id}/land"},
	"diff and interdiff": {"get /api/v1/prs/{id}/diff", "get /api/v1/prs/{id}/interdiff"},
	"reviews":            {"post /api/v1/prs/{id}/reviews", "post /api/v1/prs/{id}/amendments"},
	"review threads":     {"get /api/v1/prs/{id}", "post /api/v1/prs/{id}/threads"},
	"timeline":           {"get /api/v1/prs/{id}", "get /api/v1/issues/{id}"},
	"trace and verify":   {"get /api/v1/commits/{commit}/pr", "get /api/v1/verification"},
	"live updates":       {"get /api/v1/events"},
	"API description":    {"get /api/v1/openapi.yaml"},

	"mint add":    {"post /api/v1/issues"},
	"mint label":  {"get /api/v1/issues", "get /api/v1/labels", "post /api/v1/issues/{id}/labels"},
	"mint status": {"get /api/v1/status"},
	"mint review": {"get /api/v1/prs"},
}

// notServed are the views and commands without an API operation, and why.
// E-API-01 gets its tag on TestAPICoverage once only mint init is left.
var notServed = map[string]string{
	"mint init": "the server only runs once mint is set up",
	"mint run":  "runs start on the command line; no API operation starts one yet",
	"board":     "comes with the v2 UI (R-BRD-01 to R-BRD-03)",
}

// TestAPICoverage compares coverage with the API and the CLI:
//
//	every operation in coverage      is in openapi.yaml
//	every operation in openapi.yaml  is in coverage
//	every command                    is in coverage or notServed
//
// That openapi.yaml lists exactly the server's routes is checked in
// internal/server (E-API-02).
func TestAPICoverage(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "http://localhost/api/v1/openapi.yaml", nil)
	req.Header.Set("Authorization", "Bearer token")
	rec := httptest.NewRecorder()
	server.Handler(nil, "token", "localhost").ServeHTTP(rec, req)
	var doc struct {
		Paths map[string]map[string]any
	}
	if err := yaml.Unmarshal(rec.Body.Bytes(), &doc); err != nil || len(doc.Paths) == 0 {
		t.Fatalf("openapi.yaml: %d %v, %d paths", rec.Code, err, len(doc.Paths))
	}
	var served, used []string
	for path, operations := range doc.Paths {
		for method := range operations {
			served = append(served, method+" "+path)
		}
	}
	for what, operations := range coverage {
		for _, op := range operations {
			if !slices.Contains(served, op) {
				t.Errorf("%s needs %q, which the API does not have", what, op)
			}
		}
		used = append(used, operations...)
	}
	for _, op := range served {
		if !slices.Contains(used, op) {
			t.Errorf("%q serves no view or command: add it to coverage", op)
		}
	}
	for _, command := range Commands {
		name := "mint " + command
		if coverage[name] == nil && notServed[name] == "" {
			t.Errorf("%s has no API operation: add it to coverage, or to notServed with the reason", name)
		}
	}
}
