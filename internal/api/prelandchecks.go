package api

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"

	"github.com/rs/zerolog"

	"github.com/lasselundstenjensen/mint/internal/config"
	"github.com/lasselundstenjensen/mint/internal/core"
)

// maxCheckOutput is how much of a failing check's output, from the end,
// goes into the refusal.
const maxCheckOutput = 4000

// runPreLandChecks runs the target policy's pre-land checks, in order, in
// a temporary worktree of commit, the rebased result (R-MRG-10). It
// returns the names of the checks, all passed, or refuses at the first
// that fails, with its output.
func (s *Service) runPreLandChecks(ctx context.Context, checks []config.PreLandCheck, commit string) ([]string, error) {
	if len(checks) == 0 {
		return nil, nil
	}
	dir, remove, err := s.repo.Worktree(ctx, commit)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := remove(ctx); err != nil {
			zerolog.Ctx(ctx).Warn().Str("dir", dir).Err(err).Msg("could not remove pre-land check worktree")
		}
	}()
	var passed []string
	for _, c := range checks {
		cmd := exec.CommandContext(ctx, "sh", "-c", c.Run)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			zerolog.Ctx(ctx).Info().Str("check", c.Name).Err(err).Msg("pre-land check failed")
			return nil, fmt.Errorf("%w: pre-land check %q failed on the rebased result (%v):\n%s",
				core.ErrRule, c.Name, err, tail(out, maxCheckOutput))
		}
		passed = append(passed, c.Name)
	}
	return passed, nil
}

// tail returns at most the last n bytes of out, trimmed.
func tail(out []byte, n int) string {
	if len(out) > n {
		out = out[len(out)-n:]
	}
	return string(bytes.TrimSpace(out))
}
