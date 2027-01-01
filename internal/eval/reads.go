package eval

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/runner"
)

// Reads keeps the expected results from an agent in an eval. They are in
// this checkout of mint, and there can be more copies in the home folder. It
// still needs Go, which can be in the home folder too.
func Reads(t testing.TB) runner.Reads {
	t.Helper()
	ask := func(name string, args ...string) string {
		t.Helper()
		out, err := exec.Command(name, args...).Output()
		if err != nil {
			t.Fatalf("%s %s: %v", name, strings.Join(args, " "), err)
		}
		return strings.TrimSpace(string(out))
	}
	return runner.Reads{Hide: []string{ask("git", "rev-parse", "--show-toplevel")}, Open: []string{ask("go", "env", "GOROOT")}}
}

// OnlyBlind makes a stand-in for Claude Code, a shell script, fail if it is
// started in a way that would let an agent read the expected results.
const OnlyBlind = `case "$*" in *'"blockReadsOutsideWorkingDirectories":true'*) ;; *) echo "can read the expected results" >&2; exit 1;; esac
`
