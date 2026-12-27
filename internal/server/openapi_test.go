package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// spec is openapi.yaml as JSON values, for the schema compiler.
func spec(t *testing.T) map[string]any {
	t.Helper()
	var doc any
	if err := yaml.Unmarshal(openAPI, &doc); err != nil {
		t.Fatalf("openapi.yaml: %v", err)
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	out, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return out.(map[string]any)
}

// TestOpenAPIDocument: the schema is OpenAPI 3.2 at the API's version,
// it lists exactly the server's routes, and every JSON response schema
// in it compiles (E-API-02).
//
//	server.go routes()            openapi.yaml paths
//	"GET /api/v1/prs/{id}"   <=>  /api/v1/prs/{id}: get
func TestOpenAPIDocument(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-API-02")
	doc := spec(t)
	if v, _ := doc["openapi"].(string); !strings.HasPrefix(v, "3.2.") {
		t.Errorf("openapi = %q, want 3.2.x", v)
	}
	if v := doc["info"].(map[string]any)["version"]; v != api.Version {
		t.Errorf("info.version = %v, want %s", v, api.Version)
	}
	var documented, served []string
	for path, ops := range doc["paths"].(map[string]any) {
		for method, op := range ops.(map[string]any) {
			documented = append(documented, strings.ToUpper(method)+" "+path)
			for status := range op.(map[string]any)["responses"].(map[string]any) {
				if ptr := responseSchema(doc, path, method, status); ptr != "" {
					compile(t, doc, ptr)
				}
			}
		}
	}
	for pattern := range routes(nil) {
		served = append(served, pattern)
	}
	sort.Strings(documented)
	sort.Strings(served)
	if strings.Join(documented, "\n") != strings.Join(served, "\n") {
		t.Errorf("openapi.yaml documents\n%s\nbut the server serves\n%s", strings.Join(documented, "\n"), strings.Join(served, "\n"))
	}
}

// responseSchema returns the JSON pointer to the JSON schema of one
// response, following a $ref to components/responses, or "" when the
// response has no JSON body.
func responseSchema(doc map[string]any, path, method, status string) string {
	ptr := "#/paths/" + escape(path) + "/" + method + "/responses/" + status
	resp, ok := doc["paths"].(map[string]any)[path].(map[string]any)[method].(map[string]any)["responses"].(map[string]any)[status].(map[string]any)
	if !ok {
		return ""
	}
	if ref, ok := resp["$ref"].(string); ok {
		ptr = ref
		resp = doc["components"].(map[string]any)["responses"].(map[string]any)[strings.TrimPrefix(ref, "#/components/responses/")].(map[string]any)
	}
	content, _ := resp["content"].(map[string]any)
	if _, ok := content["application/json"]; !ok {
		return ""
	}
	return ptr + "/content/application~1json/schema"
}

func escape(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1") }

func compile(t *testing.T, doc map[string]any, ptr string) *jsonschema.Schema {
	t.Helper()
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	if err := c.AddResource("openapi.json", doc); err != nil {
		t.Fatal(err)
	}
	s, err := c.Compile("openapi.json" + ptr)
	if err != nil {
		t.Fatalf("schema %s: %v", ptr, err)
	}
	return s
}

// validate checks one API response against openapi.yaml: the status must
// be documented for the route, and a JSON body must match its schema
// (E-API-02). Responses outside the API's routes (401, 403) are skipped.
func validate(t *testing.T, req *http.Request, rec *httptest.ResponseRecorder) {
	t.Helper()
	if req.Pattern == "" || rec.Header().Get("Content-Type") != "application/json" {
		return
	}
	method, path, _ := strings.Cut(req.Pattern, " ")
	doc := spec(t)
	ptr := responseSchema(doc, path, strings.ToLower(method), strconv.Itoa(rec.Code))
	if ptr == "" {
		t.Fatalf("%s answered %d, which openapi.yaml does not document", req.Pattern, rec.Code)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("%s: not JSON: %v", req.Pattern, err)
	}
	if err := compile(t, doc, ptr).Validate(inst); err != nil {
		t.Fatalf("%s %d does not match openapi.yaml: %v\n%s", req.Pattern, rec.Code, err, rec.Body)
	}
}
