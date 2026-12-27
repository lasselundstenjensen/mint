package main

import (
	"bytes"
	"context"
	"encoding/json"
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
	return mintIn(t, dir, "", args...)
}

// mintIn is mint with stdin.
func mintIn(t *testing.T, dir, stdin string, args ...string) (string, string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(context.Background(), append(args, "-C", dir), strings.NewReader(stdin), &out, &errb)
	return out.String(), errb.String(), code
}

// mintJSON runs a command with --json, fails on error, and decodes stdout.
func mintJSON(t *testing.T, dir string, v any, args ...string) {
	t.Helper()
	out, errOut, code := mint(t, dir, append(args, "--json")...)
	if code != 0 {
		t.Fatalf("mint %v: exit %d: %s", args, code, errOut)
	}
	if err := json.Unmarshal([]byte(out), v); err != nil {
		t.Fatalf("mint %v: %v\n%s", args, err, out)
	}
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

	out, errOut, code = mintIn(t, dir, "Body.", "add", "feat: one", "--json")
	if code != 0 {
		t.Fatalf("add: %s", errOut)
	}
	eval.ValidateJSON(t, "issue", []byte(out))
	var is struct{ ID string }
	json.Unmarshal([]byte(out), &is)
	out, _, _ = mint(t, dir, "label", is.ID, "factory", "--json")
	eval.ValidateJSON(t, "issue", []byte(out))
	out, _, _ = mint(t, dir, "label", "--json")
	eval.ValidateJSON(t, "labels", []byte(out))
	out, _, _ = mint(t, dir, "status", "--json")
	eval.ValidateJSON(t, "status", []byte(out))

	// Failures answer in JSON on stderr.
	for _, args := range [][]string{{"run", "ZZZZZZZZ"}, {"nope"}, {"label", "ZZZZZZZZ", "factory"}, {"add"}} {
		out, errOut, code := mint(t, dir, append(args, "--json")...)
		if code == 0 || out != "" {
			t.Fatalf("mint %v: exit %d, stdout %q", args, code, out)
		}
		eval.ValidateJSON(t, "error", []byte(errOut))
	}
}

func TestAddLabelStatus(t *testing.T) {
	eval.Backends(t, "E-CLI-04", "E-CLI-05")
	dir := eval.Repo(t, "Alice")
	mint(t, dir, "init")
	body := filepath.Join(t.TempDir(), "spec.md")
	os.WriteFile(body, []byte("# Spec\n\nFrom a file.\n"), 0o644)

	type issue struct {
		ID, Title, Body, State string
		Labels                 []string
	}
	var a, b issue
	mintJSON(t, dir, &a, "add", "feat: from a file", "-f", body)
	if a.Body != "# Spec\n\nFrom a file.\n" || len(a.Labels) != 0 {
		t.Fatalf("add -f: %+v", a)
	}
	out, errOut, code := mintIn(t, dir, "From stdin.\n", "add", "feat: from stdin", "--json")
	if code != 0 {
		t.Fatal(errOut)
	}
	json.Unmarshal([]byte(out), &b)
	if b.Body != "From stdin.\n" || len(b.Labels) != 0 {
		t.Fatalf("add from stdin: %+v", b)
	}

	short := a.ID[len(a.ID)-8:]
	var got issue
	mintJSON(t, dir, &got, "label", short, "factory")
	if !slices.Equal(got.Labels, []string{"factory"}) {
		t.Fatalf("label: %+v", got)
	}
	if _, errOut, code := mint(t, dir, "label", short, "urgent"); code == 0 || !strings.Contains(errOut, "not in .mint/labels.yaml") {
		t.Fatalf("unknown label: %d %s", code, errOut)
	}

	var view struct {
		Issues  []issue
		Options []struct{ Name string }
	}
	mintJSON(t, dir, &view, "label")
	if len(view.Issues) != 2 || len(view.Options) != 1 || view.Options[0].Name != "factory" {
		t.Fatalf("label view: %+v", view)
	}
	text, _, _ := mint(t, dir, "label")
	for _, want := range []string{short, "factory", b.ID[len(b.ID)-8:], "(none)", "Label options"} {
		if !strings.Contains(text, want) {
			t.Errorf("mint label output lacks %q:\n%s", want, text)
		}
	}
	mintJSON(t, dir, &got, "label", short, "factory", "--remove")
	if len(got.Labels) != 0 {
		t.Fatalf("label --remove: %+v", got)
	}

	var st struct {
		Issues struct{ Open, InProgress, Done int } `json:"issues"`
		PRs    struct{ Open int }                   `json:"prs"`
	}
	mintJSON(t, dir, &st, "status")
	if st.Issues.Open != 2 || st.Issues.InProgress != 0 || st.Issues.Done != 0 || st.PRs.Open != 0 {
		t.Fatalf("status: %+v", st)
	}
	if text, _, _ := mint(t, dir, "status"); !strings.Contains(text, "Issues: 2 open") || !strings.Contains(text, "Factory: idle") {
		t.Fatalf("status text:\n%s", text)
	}
}

// nextStep matches the part of a message that says what to do next.
var nextStep = regexp.MustCompile(`\b(run|upgrade|use|see|set|fix|add|commit or stash|move|restore|give|check|put|pick|refer)\b`)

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
		{newer, []string{"init"}},
	}
	ready := eval.Repo(t, "Alice")
	mint(t, ready, "init")
	cases = append(cases,
		tc{ready, []string{"add"}},
		tc{ready, []string{"add", "a", "b"}},
		tc{ready, []string{"add", "  "}},
		tc{ready, []string{"add", "x", "-f", "/nonexistent/file"}},
		tc{ready, []string{"add", "see other/repo#4"}},
		tc{ready, []string{"label", "ZZZZZZZZ", "factory"}},
		tc{ready, []string{"label", "only-one"}},
		tc{ready, []string{"label", "--remove"}},
		tc{ready, []string{"status", "extra"}},
		tc{ready, []string{"run", "ZZZZZZZZ"}},
	)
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
