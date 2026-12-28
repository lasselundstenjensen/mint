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

	"github.com/rs/zerolog"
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
	start := time.Now()
	err := cmd.Run()
	if err != nil {
		// stdout is returned too: some commands, such as merge-tree, report
		// on stdout when they fail.
		err = &GitError{Args: args, Stderr: strings.TrimSpace(errb.String()), Err: err}
	}
	// A failure is often an answer, such as "no such ref", so it is no warning.
	zerolog.Ctx(ctx).Debug().Strs("args", args).Str("dir", g.Dir).Dur("duration", time.Since(start)).Err(err).Msg("git command")
	return out.String(), err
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
