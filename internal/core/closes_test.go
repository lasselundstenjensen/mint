package core

import (
	"slices"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestClosingRefs: "Closes <issue>" in a PR description names an issue the
// PR closes when it lands (R-ISS-03). One keyword per issue.
//
//	description                          refs
//	"Closes 4XKZ8M2Q"                    [4XKZ8M2Q]
//	"closes #4XKZ8M2Q."                  [4XKZ8M2Q]      any case, # and punctuation
//	"Closes AAAABBBB\nCloses CCCCDDDD"   [AAAABBBB CCCCDDDD]
//	"Closes AAAABBBB, closes AAAABBBB"   [AAAABBBB]      once each
//	"Closes the gap"                     []              not an ID (too short,
//	"Closes everything"                  []              or I, L, O, U)
//	"Encloses AAAABBBB"                  []              whole word only
func TestClosingRefs(t *testing.T) {
	eval.Rule(t, "E-ISS-01")
	cases := map[string][]string{
		"Closes 4XKZ8M2Q":                   {"4XKZ8M2Q"},
		"Fix it.\n\ncloses #4xkz8m2q.":      {"4XKZ8M2Q"},
		"Closes AAAABBBB\nCloses CCCCDDDD":  {"AAAABBBB", "CCCCDDDD"},
		"Closes AAAABBBB, closes AAAABBBB":  {"AAAABBBB"},
		"Closes 01JQ7Z9K8M2Q4XKZ8M2Q4XKZ8M": {"01JQ7Z9K8M2Q4XKZ8M2Q4XKZ8M"},
		"Closes the gap":                    nil,
		"Closes everything":                 nil,
		"Encloses AAAABBBB":                 nil,
		"":                                  nil,
	}
	for text, want := range cases {
		if got := ClosingRefs(text); !slices.Equal(got, want) {
			t.Errorf("ClosingRefs(%q) = %q, want %q", text, got, want)
		}
	}
}
