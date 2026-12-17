package eval

import (
	"bytes"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/lasselundstenjensen/mint/schema"
)

// ValidateJSON fails the test unless data validates against the named
// schema in mint's schema package, e.g. "record" for record.schema.json.
func ValidateJSON(t testing.TB, name string, data []byte) {
	t.Helper()
	file := name + ".schema.json"
	src, err := schema.FS.ReadFile(file)
	if err != nil {
		t.Fatalf("no schema %s: %v", file, err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(src))
	if err != nil {
		t.Fatalf("schema %s: %v", file, err)
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	if err := c.AddResource(file, doc); err != nil {
		t.Fatal(err)
	}
	sch, err := c.Compile(file)
	if err != nil {
		t.Fatalf("schema %s: %v", file, err)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("not JSON: %v\n%s", err, data)
	}
	if err := sch.Validate(inst); err != nil {
		t.Fatalf("does not match %s: %v\n%s", file, err, data)
	}
}
