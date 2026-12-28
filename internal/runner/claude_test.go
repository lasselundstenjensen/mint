package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeClaude is a stand-in for the claude command. It writes down how it
// was called and then does what the script says.
//
//	claude --version   →  9.9.9 (Claude Code)
//	claude -p ...      →  args.txt, stdin.txt and pwd.txt in dir, then script
func fakeClaude(t *testing.T, script string) (c ClaudeCode, dir string) {
	t.Helper()
	dir = t.TempDir()
	path := filepath.Join(dir, "claude")
	body := "#!/bin/sh\n" +
		`if [ "$1" = --version ]; then echo "9.9.9 (Claude Code)"; exit; fi` + "\n" +
		`printf '%s\n' "$@" > ` + dir + "/args.txt; cat > " + dir + "/stdin.txt; pwd > " + dir + "/pwd.txt\n" + script + "\n"
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return ClaudeCode{Command: path}, dir
}

func task(t *testing.T) Task {
	return Task{Dir: t.TempDir(), Role: "You review.", Input: "Review PR 1.", Model: "some-model",
		Tools: []string{"Read", "Grep"}, Schema: `{"type":"object"}`, MaxTime: time.Minute, MaxUSD: 2.5}
}

// TestClaudeCode: a run gives Claude Code the task and its limits, and
// returns the JSON answer (ADR 0011).
//
//	Task ──► claude -p, in Task.Dir, input on stdin ──► structured_output
func TestClaudeCode(t *testing.T) {
	claude, dir := fakeClaude(t, `echo '{"type":"result","subtype":"success","is_error":false,"result":"Done.","structured_output":{"verdict":"approve"},"total_cost_usd":0.12}'`)
	in := task(t)
	got, err := claude.Run(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Answer) != `{"verdict":"approve"}` || got.CostUSD != 0.12 || got.Version != "9.9.9 (Claude Code)" || !strings.Contains(got.Output, `"result":"Done."`) {
		t.Errorf("result: %+v", got)
	}
	read := func(name string) string {
		data, _ := os.ReadFile(filepath.Join(dir, name))
		return string(data)
	}
	if read("stdin.txt") != in.Input || filepath.Base(strings.TrimSpace(read("pwd.txt"))) != filepath.Base(in.Dir) {
		t.Errorf("input %q in %q", read("stdin.txt"), read("pwd.txt"))
	}
	args := "\n" + read("args.txt")
	for _, want := range []string{
		"-p", "--model\nsome-model", "--append-system-prompt\nYou review.", "--json-schema\n{\"type\":\"object\"}",
		"--tools\nRead,Grep", "--max-budget-usd\n2.5",
		"--permission-mode\ndontAsk",                   // what is not allowed is denied, never asked
		"--setting-sources\nuser\n--strict-mcp-config", // nothing the repository configures is loaded
		`"failIfUnavailable":true`, `"allowUnsandboxedCommands":false`,
	} {
		if !strings.Contains(args, want) {
			t.Errorf("claude was not called with %q:%s", want, args)
		}
	}
}

// TestClaudeCodeFails: a run without an answer is an error that says why,
// and what Claude Code wrote is kept for the log.
func TestClaudeCodeFails(t *testing.T) {
	for name, c := range map[string]struct{ script, want string }{
		"not signed in": {`echo '{"type":"result","subtype":"success","is_error":true,"result":"Not logged in"}'; exit 1`, "claude failed: Not logged in"},
		"over budget":   {`echo '{"type":"result","subtype":"error_max_budget_usd","is_error":true}'; exit 1`, "error_max_budget_usd"},
		"no sandbox":    {`echo "Error: sandbox required but unavailable" >&2; exit 1`, "sandbox required but unavailable"},
		"no answer":     {`echo '{"type":"result","subtype":"success","is_error":false,"result":"I would rather not."}'`, "no answer in the asked form: I would rather not."},
		"null answer":   {`echo '{"type":"result","subtype":"success","result":"Hm.","structured_output":null}'`, "no answer in the asked form: Hm."},
		"not JSON":      {`echo hello`, "hello"},
	} {
		claude, _ := fakeClaude(t, c.script)
		got, err := claude.Run(context.Background(), task(t))
		if err == nil || !strings.Contains(err.Error(), c.want) || got.Output == "" {
			t.Errorf("%s: %v (output %q), want an error containing %q", name, err, got.Output, c.want)
		}
	}
	if _, err := (ClaudeCode{Command: "no-such-claude"}).Run(context.Background(), task(t)); err == nil || !strings.Contains(err.Error(), "install Claude Code") {
		t.Errorf("not installed: %v", err)
	}
}

// TestClaudeCodeStops: a run ends at its time limit, or when mint is
// stopped, together with what it started.
func TestClaudeCodeStops(t *testing.T) {
	claude, _ := fakeClaude(t, "exec sleep 60")
	start := time.Now()
	in := task(t)
	in.MaxTime = 300 * time.Millisecond
	if _, err := claude.Run(context.Background(), in); err == nil || !strings.Contains(err.Error(), "time limit of 300ms") {
		t.Errorf("past the limit: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, err := claude.Run(ctx, task(t)); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("mint stopped: %v", err)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("stopping took %s", took)
	}
}
