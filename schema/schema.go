// Package schema holds the JSON Schemas that describe mint's formats: the
// stored record format (R-NF-03, R-CORE-03) and the CLI's --json output
// (R-CLI-02). They are the documented contract; tests validate real output
// against them (E-CORE-03, E-CLI-01).
package schema

import "embed"

// FS holds every schema file, named <name>.schema.json.
//
//go:embed *.schema.json
var FS embed.FS
