package eval

import (
	"os"
	"path/filepath"
	"testing"
)

// TestHashInputs: which changes need a new run of the agents.
//
//	about a case, its project   yes
//	its answer                  no, that changes only the scores
func TestHashInputs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "clean", "answer"), 0o755); err != nil {
		t.Fatal(err)
	}
	hash := func() string {
		return HashInputs(t, "reviewer", []string{"internal/api/reviewerinput.go"}, dir)
	}
	writeFiles(t, dir, map[string]string{"clean/case.yaml": "issue: {}\n"})
	before := hash()
	writeFiles(t, dir, map[string]string{"clean/answer/answer.yaml": "verdict: approve\n"})
	if hash() != before {
		t.Error("an answer needs a new run")
	}
	writeFiles(t, dir, map[string]string{"clean/case.yaml": "pr: {}\n"})
	if hash() == before {
		t.Error("another PR needs no new run")
	}
}

// TestWithoutComments: a comment in mint's code needs no new run, any other
// change does.
func TestWithoutComments(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	code := func(text string) string {
		writeFiles(t, dir, map[string]string{"x.go": text})
		return string(withoutComments(t, filepath.Join(dir, "x.go")))
	}
	before := code("package x\n\nvar a = \"b\"\n")
	if code("// Package x.\npackage x\n\n// a is b.\nvar a = \"b\" // yes\n") != before {
		t.Error("a comment counts as a change")
	}
	if code("package x\n\nvar a = \"c\"\n") == before {
		t.Error("a changed text does not count")
	}
}
