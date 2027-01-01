package eval

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// PassesHidden runs the Go tests of the project in dir together with a file
// of tests that no agent saw. The file stays in dir as hidden_test.go.
func PassesHidden(t testing.TB, dir, file string) (passed bool, output string) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "hidden_test.go"), data, 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "./...")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return err == nil, string(out)
}

// Patch is the difference between two commits, in a form that Apply takes.
func Patch(t testing.TB, dir, commits string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "patch") // Git trims, a patch may not be
	Git(t, dir, "diff", "--binary", "--no-renames", "--output="+file, commits)
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Apply makes the changes of a patch to the files in dir, and returns which
// files those are.
func Apply(t testing.TB, dir, patch string) []string {
	t.Helper()
	if patch == "" {
		return nil
	}
	file := filepath.Join(t.TempDir(), "patch")
	if err := os.WriteFile(file, []byte(patch), 0o644); err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, line := range strings.Split(strings.TrimSuffix(Git(t, dir, "apply", "--numstat", "-z", file), "\x00"), "\x00") {
		files = append(files, line[strings.LastIndex(line, "\t")+1:])
	}
	Git(t, dir, "apply", file)
	return files
}
