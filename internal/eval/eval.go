// Package eval is mint's eval harness (R-EVAL-01..03, R-EVAL-09, ADR 0004).
//
// Code-check eval rules are ordinary Go tests. A test says which rules it
// checks by calling Rule (or Backends, for rules that run on every
// backend) with their E-IDs as string literals. The harness's own tests
// read docs/spec/ and every *_test.go file to check that the spec is
// consistent and that every tag names a real rule (E-HAR-01, E-HAR-04),
// and report which rules have a check yet.
//
// Only tests import this package. It is never part of the mint binary, and
// evals never run in a managed project (R-EVAL-09, E-HAR-06).
package eval

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// BackendNames are the state backends every `all` rule runs on (R-ARCH-06).
// The GitHub backend joins in M11.
var BackendNames = []string{"local"}

var ruleID = regexp.MustCompile(`^E-[A-Z]+-[0-9]{2}$`)

// Rule tags the calling test as a check of the given eval rules. The IDs
// must be string literals so the harness can find them without running
// the test.
func Rule(t testing.TB, ids ...string) {
	t.Helper()
	for _, id := range ids {
		if !ruleID.MatchString(id) {
			t.Fatalf("eval.Rule: %q is not an eval rule ID like E-CORE-01", id)
		}
	}
	t.Logf("eval rules: %s", strings.Join(ids, ", "))
}

// Backends tags the calling test as a check of rules that run on every
// backend and returns the backends to run it on, one subtest each, so
// results are reported per rule and backend (E-HAR-04).
func Backends(t testing.TB, ids ...string) []string {
	t.Helper()
	Rule(t, ids...)
	return BackendNames
}

// Root returns the root of mint's own repository, found from the test's
// working directory.
func Root(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above the test directory")
		}
		dir = parent
	}
}

// Git runs git in dir and fails the test on error.
func Git(t testing.TB, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// Repo makes a throwaway repository with one commit on main, and the
// identity of name (email: lowercase name at example.com).
func Repo(t testing.TB, name string) string {
	t.Helper()
	dir := t.TempDir()
	Git(t, dir, "init", "-q", "-b", "main")
	Identity(t, dir, name)
	Git(t, dir, "commit", "-q", "--allow-empty", "-m", "chore: init")
	return dir
}

// Identity sets the git identity of a repository.
func Identity(t testing.TB, dir, name string) {
	t.Helper()
	Git(t, dir, "config", "user.name", name)
	Git(t, dir, "config", "user.email", strings.ToLower(name)+"@example.com")
	Git(t, dir, "config", "commit.gpgsign", "false")
}
