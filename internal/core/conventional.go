package core

import (
	"fmt"
	"regexp"
	"strings"
)

// CommitTypes are the Conventional Commit types mint accepts (CLAUDE.md).
var CommitTypes = []string{"feat", "fix", "docs", "style", "refactor", "perf", "test", "build", "ci", "chore", "revert"}

var headerRE = regexp.MustCompile(`^([a-z]+)(\([a-z0-9][a-z0-9._/-]*\))?(!)?: (\S.*)$`)

// CheckCommitMessage reports why msg is not a Conventional Commit 1.0.0
// message as mint writes them (R-CORE-06), or nil if it is one. The header
// is at most 72 characters, the description starts lowercase and has no
// trailing period, and a body is separated from the header by a blank line.
func CheckCommitMessage(msg string) error {
	lines := strings.Split(strings.TrimRight(msg, "\n"), "\n")
	header := lines[0]
	m := headerRE.FindStringSubmatch(header)
	if m == nil {
		return fmt.Errorf("header %q is not <type>(<scope>)!: <description>", header)
	}
	known := false
	for _, t := range CommitTypes {
		known = known || t == m[1]
	}
	switch desc := m[4]; {
	case !known:
		return fmt.Errorf("unknown commit type %q: use one of %s", m[1], strings.Join(CommitTypes, ", "))
	case len(header) > 72:
		return fmt.Errorf("header is %d characters, the limit is 72", len(header))
	case strings.HasSuffix(desc, "."):
		return fmt.Errorf("description %q ends with a period", desc)
	case desc[0] >= 'A' && desc[0] <= 'Z':
		return fmt.Errorf("description %q starts with an uppercase letter", desc)
	case len(lines) > 1 && lines[1] != "":
		return fmt.Errorf("the header must be followed by a blank line")
	}
	if m[3] == "!" && !strings.Contains(msg, "BREAKING CHANGE: ") {
		return fmt.Errorf("a breaking change (!) needs a BREAKING CHANGE: footer")
	}
	return nil
}
