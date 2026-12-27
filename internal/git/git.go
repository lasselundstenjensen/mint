// Package git runs git commands. Backends and the workspace share it.
package git

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// Git runs git commands in one repository.
type Git struct {
	Dir string
	Env []string
}

// Run runs git with args and returns trimmed stdout.
func (g *Git) Run(ctx context.Context, stdin string, args ...string) (string, error) {
	return g.RunEnv(ctx, nil, stdin, args...)
}

// RunEnv is Run with extra environment variables.
func (g *Git) RunEnv(ctx context.Context, env []string, stdin string, args ...string) (string, error) {
	out, err := g.RunRaw(ctx, env, stdin, args...)
	return strings.TrimRight(out, "\n"), err
}

// RunRaw returns stdout exactly as git wrote it, also when git fails.
func (g *Git) RunRaw(ctx context.Context, env []string, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = g.Dir
	// When ctx ends, ask git to stop, so that it removes its lock files and
	// stops its own helpers, such as the one that talks to the network. A
	// killed git leaves them running with our pipes open.
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = append(append(append(os.Environ(), g.Env...), env...), "GIT_TERMINAL_PROMPT=0")
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		// stdout is returned too: some commands, such as merge-tree, report
		// on stdout when they fail.
		return out.String(), &GitError{Args: args, Stderr: strings.TrimSpace(errb.String()), Err: err}
	}
	return out.String(), nil
}

// GitError carries git's stderr so callers can report it.
type GitError struct {
	Args   []string
	Stderr string
	Err    error
}

func (e *GitError) Error() string {
	return fmt.Sprintf("git %s: %s", strings.Join(e.Args, " "), e.Stderr)
}

func (e *GitError) Unwrap() error { return e.Err }
