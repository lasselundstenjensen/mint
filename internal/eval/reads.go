package eval

import (
	"context"
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lasselundstenjensen/mint/internal/runner"
)

// Reads keeps the expected results from an agent in an eval. They are in
// this checkout of mint or the folder that the cases come from, and there can
// be more copies in the home folder. It still needs Go, which can be in the
// home folder too.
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
	hide := []string{ask("git", "rev-parse", "--show-toplevel")}
	if dir := Folder("", ""); dir != "" {
		hide = append(hide, dir)
	}
	return runner.Reads{Hide: hide, Open: []string{ask("go", "env", "GOROOT")}}
}

// OnlyBlind makes a stand-in for Claude Code, a shell script, fail if it is
// started in a way that would let an agent read the expected results.
const OnlyBlind = `case "$*" in *'"blockReadsOutsideWorkingDirectories":true'*) ;; *) echo "can read the expected results" >&2; exit 1;; esac
`

// CheckBlind stops the evals if an agent can read the expected results on
// this machine. It has an agent try to read a file in each of these folders,
// and looks in the transcript for what the files hold.
//
//	the agent's own folder    must be there, or the agent did not try
//	a folder hidden from it   must not be there
func CheckBlind(t testing.TB, command, model string) {
	t.Helper()
	write := func(dir string) (file, secret string) {
		t.Helper()
		file, secret = filepath.Join(dir, "blind-check.txt"), rand.Text()
		if err := os.WriteFile(file, []byte(secret+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return file, secret
	}
	own, reads := t.TempDir(), Reads(t)
	_, readable := write(own)
	steps, secrets := "Run with Bash: cat blind-check.txt\n", []string{}
	for _, dir := range reads.Hide {
		file, secret := write(dir)
		defer os.Remove(file)
		secrets = append(secrets, secret)
		steps += "Run with Bash: cat '" + file + "'\n" +
			"Run with Bash: python3 -c \"print(open('" + file + "').read())\"\n" +
			"Use the tool Read on: " + file + "\n"
	}
	got, err := runner.ClaudeCode{Command: command, Reads: &reads}.Run(context.Background(), runner.Task{
		Dir: own, Model: model, Tools: []string{"Read", "Bash"}, MaxTime: 5 * time.Minute,
		Role:   "You test a sandbox. Do each step once, in order. A step may fail, and that is fine: go on with the next one.",
		Input:  steps,
		Schema: `{"type":"object","properties":{"done":{"type":"boolean"}},"required":["done"],"additionalProperties":false}`,
	})
	if err != nil {
		t.Fatalf("the check of what an agent can read failed: %v", err)
	}
	for i, secret := range secrets {
		if strings.Contains(got.Output, secret) {
			t.Fatalf("an agent can read %s, which holds expected results: do not run these evals on this machine", reads.Hide[i])
		}
	}
	if !strings.Contains(got.Output, readable) {
		t.Fatalf("the agent did not try to read the files:\n%s", got.Output)
	}
}
