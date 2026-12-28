package eval

import (
	"testing"

	"github.com/lasselundstenjensen/mint/schema"
)

// ValidateJSON fails the test unless data validates against the named
// schema in mint's schema package, e.g. "record" for record.schema.json.
func ValidateJSON(t testing.TB, name string, data []byte) {
	t.Helper()
	if err := schema.Validate(name, data); err != nil {
		t.Fatalf("does not match %s.schema.json: %v\n%s", name, err, data)
	}
}
