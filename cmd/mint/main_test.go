package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// mint runs the CLI in dir and returns stdout, stderr and the exit code.
func mint(t *testing.T, dir string, args ...string) (string, string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(context.Background(), append(args, "-C", dir), &out, &errb)
	return out.String(), errb.String(), code
}

func TestCommandSet(t *testing.T) {
	eval.Rule(t, "E-CLI-03", "E-HAR-06")
	want := []string{"init", "add", "label", "run", "status", "review"}
	if !slices.Equal(Commands, want) {
		t.Fatalf("commands %v, want exactly %v", Commands, want)
	}
	listed := regexp.MustCompile(`(?m)^  mint (\w+)`).FindAllStringSubmatch(usage, -1)
	var got []string
	for _, m := range listed {
		got = append(got, m[1])
	}
	if !slices.Equal(got, want) {
		t.Fatalf("help lists %v, want %v", got, want)
	}
	dir := eval.Repo(t, "Alice")
	for _, cmd := range []string{"pr", "eval", "evals", "config", "trace", "verify", "migrate", "board"} {
		if _, errOut, code := mint(t, dir, cmd); code != 2 || !strings.Contains(errOut, "unknown command") {
			t.Errorf("mint %s: exit %d, %s", cmd, code, errOut)
		}
	}
}

func TestJSONOutput(t *testing.T) {
	eval.Backends(t, "E-CLI-01")
	dir := eval.Repo(t, "Alice")
	out, errOut, code := mint(t, dir, "init", "--json")
	if code != 0 {
		t.Fatalf("init: %s", errOut)
	}
	eval.ValidateJSON(t, "init", []byte(out))
	out, _, _ = mint(t, dir, "init", "--json")
	eval.ValidateJSON(t, "init", []byte(out))
	// Commands not built yet still answer in JSON, as errors.
	for _, cmd := range Commands[1:] {
		out, errOut, code := mint(t, dir, cmd, "--json")
		if code == 0 || out != "" {
			t.Fatalf("mint %s: exit %d, stdout %q", cmd, code, out)
		}
		eval.ValidateJSON(t, "error", []byte(errOut))
	}
	_, errOut, _ = mint(t, dir, "nope", "--json")
	eval.ValidateJSON(t, "error", []byte(errOut))
}

// nextStep matches the part of a message that says what to do next.
var nextStep = regexp.MustCompile(`\b(run|upgrade|use|see|set|fix|add|commit or stash|move|restore)\b`)

func TestFailuresAreActionable(t *testing.T) {
	eval.Backends(t, "E-CLI-02")
	notGit := t.TempDir()
	fresh := eval.Repo(t, "Alice")
	newer := eval.Repo(t, "Alice")
	mint(t, newer, "init")
	os.WriteFile(filepath.Join(newer, ".mint", "config.yaml"), []byte("layout: 7\nbackend: local\n"), 0o644)
	badCfg := eval.Repo(t, "Alice")
	mint(t, badCfg, "init")
	os.WriteFile(filepath.Join(badCfg, ".mint", "labels.yaml"), []byte("labels: []\n"), 0o644)

	type tc struct {
		dir  string
		args []string
	}
	cases := []tc{
		{notGit, []string{"init"}},
		{fresh, []string{"nope"}},
		{fresh, []string{"init", "--bogus"}},
		{fresh, []string{"init", "extra"}},
		{badCfg, []string{"init"}},
	}
	for _, cmd := range Commands[1:] {
		cases = append(cases, tc{notGit, []string{cmd}}, tc{fresh, []string{cmd}},
			tc{newer, []string{cmd}}, tc{badCfg, []string{cmd}})
	}
	for _, c := range cases {
		_, errOut, code := mint(t, c.dir, c.args...)
		if code == 0 {
			t.Errorf("mint %v: exit 0", c.args)
			continue
		}
		msg := strings.TrimSpace(errOut)
		if !strings.HasPrefix(msg, "mint: ") || !nextStep.MatchString(msg) {
			t.Errorf("mint %v: message does not say what to do next: %q", c.args, msg)
		}
	}
}

func TestEveryCommandChecksLayoutFirst(t *testing.T) {
	eval.Rule(t, "E-NF-02")
	dir := eval.Repo(t, "Alice")
	for _, cmd := range Commands[1:] {
		if _, errOut, _ := mint(t, dir, cmd); !strings.Contains(errOut, "not set up") || !strings.Contains(errOut, "run mint init") {
			t.Errorf("mint %s before init: %s", cmd, errOut)
		}
	}
	mint(t, dir, "init")
	os.WriteFile(filepath.Join(dir, ".mint", "config.yaml"), []byte("layout: 7\nbackend: local\n"), 0o644)
	eval.Git(t, dir, "commit", "-qam", "chore: pretend a newer mint wrote this")
	head := eval.Git(t, dir, "rev-parse", "HEAD")
	for _, cmd := range Commands {
		if _, errOut, code := mint(t, dir, cmd); code == 0 || !strings.Contains(errOut, "upgrade mint") {
			t.Errorf("mint %s on a newer layout: exit %d %s", cmd, code, errOut)
		}
	}
	if eval.Git(t, dir, "rev-parse", "HEAD") != head || eval.Git(t, dir, "status", "--porcelain") != "" {
		t.Fatal("a refused command changed the repository")
	}
}
