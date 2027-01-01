package eval

import (
	"os"
	"os/exec"
	"path/filepath"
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
