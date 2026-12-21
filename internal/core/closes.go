package core

import (
	"regexp"
	"strings"
)

// closingRef matches "Closes <issue>": the keyword, then an issue ID or
// its last 8 or more characters, optionally after "#" (R-ISS-03).
var closingRef = regexp.MustCompile(`(?i)\bcloses\s+#?([0-9A-HJKMNP-TV-Z]{8,26})\b`)

// ClosingRefs returns the issue references a PR description closes, in
// upper case, once each, in the order they appear.
func ClosingRefs(text string) []string {
	var out []string
	for _, m := range closingRef.FindAllStringSubmatch(text, -1) {
		if ref := strings.ToUpper(m[1]); !contains(out, ref) {
			out = append(out, ref)
		}
	}
	return out
}
