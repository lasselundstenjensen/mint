// Package runner runs an agent as one process of a coding agent CLI (ADR
// 0012). It knows nothing of issues, PRs or records.
package runner

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// Task is what one run of an agent gets.
type Task struct {
	Dir     string   // where it works; the only place it can write
	Role    string   // the agent's own prompt: who it is and how it works
	Input   string   // what to work on, as text
	Model   string   // model ID
	Tools   []string // the only built-in tools it has; without Edit, Write and Bash it can only read
	Schema  string   // JSON schema of the answer
	MaxTime time.Duration
}

// Result is what came out of a run. After an error it holds what is known.
type Result struct {
	Answer  json.RawMessage // follows Task.Schema
	Version string          // of the CLI
	Output  string          // all the agent said and did, for the run's log: see transcript
}

// ClaudeCode runs agents with Claude Code, which the user has installed and
// signed in to. mint never sees the sign-in.
type ClaudeCode struct {
	Command string // "claude", or a path
	Reads   *Reads // nil: an agent's commands can read what the user can
}

// Reads keeps the user's files from an agent: it can read its own folder and
// the system's files, but nothing in home folders and on other disks. An
// eval needs this, as the expected results are in such a folder.
type Reads struct {
	Hide []string // folders it cannot read either, wherever they are
	Open []string // folders it can read nevertheless
}

// settings make Claude Code run shell commands in its sandbox, or not start,
// and keep the user's settings, which can hold an API key, from the agent.
func (c ClaudeCode) settings() (string, error) {
	sandbox := map[string]any{"enabled": true, "failIfUnavailable": true, "allowUnsandboxedCommands": false, "autoAllowBashIfSandboxed": true}
	permissions := map[string]any{"deny": []string{"Read(~/.claude/settings.json)"}}
	if c.Reads != nil {
		permissions["blockReadsOutsideWorkingDirectories"] = true
		sandbox["filesystem"] = map[string]any{"denyRead": append([]string{}, c.Reads.Hide...), "allowRead": append([]string{}, c.Reads.Open...)}
		hidden := []map[string]string{}
		for _, name := range modelKeys {
			hidden = append(hidden, map[string]string{"name": name, "mode": "deny"})
		}
		sandbox["credentials"] = map[string]any{"envVars": hidden}
	}
	data, err := json.Marshal(map[string]any{"sandbox": sandbox, "permissions": permissions})
	return string(data), err
}

// hideKeys makes Claude Code keep API keys and tokens in its environment
// from the commands it runs, so that an agent cannot commit them (R-AGT-10).
// On Linux it also turns the sandbox's limits on reading off, so with Reads
// only modelKeys are kept from the commands.
const hideKeys = "CLAUDE_CODE_SUBPROCESS_ENV_SCRUB"

// modelKeys can hold what gives access to the model.
var modelKeys = []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_CUSTOM_HEADERS", "CLAUDE_CODE_OAUTH_TOKEN"}

// allowed is what the agent may do without asking, with the tools it has:
//
//	Bash         any command, because each one runs in the sandbox
//	Edit(./**)   change files in Task.Dir, with Edit and Write
//
// Claude Code still refuses changes to its own settings and to git's hooks.
const allowed = "Bash,Edit(./**)"

// Run runs the task to its end and returns the answer.
func (c ClaudeCode) Run(ctx context.Context, task Task) (Result, error) {
	version, err := exec.CommandContext(ctx, c.Command, "--version").Output()
	if errors.Is(err, exec.ErrNotFound) {
		return Result{}, fmt.Errorf("%s was not found: install Claude Code and sign in to it", c.Command)
	}
	if err != nil {
		return Result{}, fmt.Errorf("%s --version: %w", c.Command, err)
	}
	settings, err := c.settings()
	if err != nil {
		return Result{}, err
	}
	limited, cancel := context.WithTimeout(ctx, task.MaxTime)
	defer cancel()
	cmd := exec.CommandContext(limited, c.Command, "-p",
		"--model", task.Model,
		"--append-system-prompt", task.Role,
		"--output-format", "stream-json", "--verbose", "--json-schema", task.Schema,
		"--tools", strings.Join(task.Tools, ","),
		"--allowedTools", allowed,
		// Nobody is there to ask: what is not allowed is denied.
		"--permission-mode", "dontAsk", "--permission-prompts", "none",
		// The repository's settings, hooks and MCP servers are not loaded.
		"--setting-sources", "user", "--strict-mcp-config",
		// Nor are the user's own instructions, plugins, hooks and tools: an
		// agent works the same for everyone. Sign-in, endpoint and model names
		// still come from the user's settings.
		"--safe-mode", "--disallowedTools", "mcp__*",
		"--settings", settings,
		"--no-session-persistence",
	)
	cmd.Dir = task.Dir
	// How to reach the model, such as ANTHROPIC_BASE_URL, is in the environment.
	scrub := "1"
	if c.Reads != nil {
		scrub = "0"
	}
	cmd.Env = append(os.Environ(), hideKeys+"="+scrub)
	cmd.Stdin = strings.NewReader(task.Input)
	// SIGTERM lets Claude Code stop the commands it started.
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 5 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	failed := cmd.Run()

	kept, last := transcript(stdout.Bytes())
	res := Result{Version: strings.TrimSpace(string(version)), Output: kept + stderr.String()}
	var out struct {
		Subtype string          `json:"subtype"`
		IsError bool            `json:"is_error"`
		Result  string          `json:"result"`
		Answer  json.RawMessage `json:"structured_output"`
	}
	readable := json.Unmarshal(last, &out) == nil
	switch {
	case ctx.Err() != nil:
		return res, ctx.Err()
	case limited.Err() != nil:
		return res, fmt.Errorf("the agent passed its time limit of %s", task.MaxTime)
	case !readable:
		return res, fmt.Errorf("claude failed (%v): %s", failed, strings.TrimSpace(res.Output))
	case out.IsError || failed != nil:
		return res, fmt.Errorf("claude failed: %s", cmp.Or(out.Result, out.Subtype))
	case len(out.Answer) == 0 || string(out.Answer) == "null":
		return res, fmt.Errorf("the agent gave no answer in the asked form: %s", out.Result)
	}
	res.Answer = out.Answer
	return res, nil
}

// transcript takes from what the CLI wrote, one JSON object per line, what
// tells how the run went, and the result it ended with.
//
//	assistant   what the agent said and which tools it used
//	user        what came back from the tools
//	result      the answer, or why there is none
//	(no JSON)   an error
//
// The other lines are progress, or repeat these piece by piece.
func transcript(stdout []byte) (kept string, result []byte) {
	var b strings.Builder
	for line := range bytes.Lines(stdout) {
		var event struct{ Type string }
		if json.Unmarshal(line, &event) == nil {
			switch event.Type {
			case "assistant", "user", "":
			case "result":
				result = line
			default:
				continue
			}
		}
		b.Write(line)
	}
	return b.String(), result
}
