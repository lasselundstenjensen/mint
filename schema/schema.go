// Package schema holds the JSON Schemas that describe mint's formats: the
// stored record format (R-NF-03, R-CORE-03), the CLI's --json output
// (R-CLI-02) and what agents answer (ADR 0011). They are the documented
// contract; tests validate real output against them (E-CORE-03, E-CLI-01).
package schema

import (
	"bytes"
	"embed"
	"fmt"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// FS holds every schema file, named <name>.schema.json.
//
//go:embed *.schema.json
var FS embed.FS

// Validate reports how data differs from the named schema, e.g. "record"
// for record.schema.json.
func Validate(name string, data []byte) error {
	file := name + ".schema.json"
	src, err := FS.ReadFile(file)
	if err != nil {
		return fmt.Errorf("no schema %s: %w", file, err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(src))
	if err != nil {
		return fmt.Errorf("schema %s: %w", file, err)
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	if err := c.AddResource(file, doc); err != nil {
		return err
	}
	sch, err := c.Compile(file)
	if err != nil {
		return fmt.Errorf("schema %s: %w", file, err)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("not JSON: %w", err)
	}
	return sch.Validate(inst)
}
