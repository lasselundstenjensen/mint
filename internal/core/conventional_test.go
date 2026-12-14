package core

import (
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

func TestCheckCommitMessage(t *testing.T) {
	eval.Rule(t, "E-CORE-05")
	good := []string{
		"feat: add a thing",
		"fix(merge): keep Reviewed-by trailers on squash-rebase",
		"chore(pr): open 01JF0000000000000000000000\n\nfeat: x\n",
		"refactor(review)!: store anchors as commit + path + line range\n\nBREAKING CHANGE: migrate with mint init.",
		"docs(spec): outline requirements and eval rules\n\nBody.\n\nRefs: #1\nCo-Authored-By: A <a@example.com>",
	}
	for _, m := range good {
		if err := CheckCommitMessage(m); err != nil {
			t.Errorf("%q: %v", m, err)
		}
	}
	bad := map[string]string{
		"Add a thing":                        "not <type>",
		"feature: add":                       "unknown commit type",
		"feat(PR): add":                      "not <type>",
		"feat: Add a thing":                  "uppercase",
		"feat: add a thing.":                 "period",
		"feat:add":                           "not <type>",
		"feat: " + strings.Repeat("x", 70):   "limit is 72",
		"feat: add\nbody without blank line": "blank line",
		"feat!: drop flag":                   "BREAKING CHANGE",
	}
	for m, want := range bad {
		if err := CheckCommitMessage(m); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want error containing %q", m, err, want)
		}
	}
}
