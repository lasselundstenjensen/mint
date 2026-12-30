package api

import (
	"context"
	"fmt"
	"strings"

	"github.com/lasselundstenjensen/mint/internal/config"
	"github.com/lasselundstenjensen/mint/internal/core"
)

// checkAgentCommits reports why mint may not take the commits an agent made
// on top of from: they rewrite history, change mint's own config (R-AGT-08)
// or lack a proper message (R-AGT-04).
func (s *Service) checkAgentCommits(ctx context.Context, from, head string) error {
	base, err := s.repo.MergeBase(ctx, from, head)
	if err != nil {
		return err
	}
	if base != from {
		return fmt.Errorf("the agent rewrote history: its commits do not follow %s", from)
	}
	files, err := s.repo.DiffFiles(ctx, from, head)
	if err != nil {
		return err
	}
	for _, f := range files {
		for _, path := range []string{f.Path, f.OldPath} {
			if strings.HasPrefix(path, config.Dir+"/") {
				return fmt.Errorf("the agent changed %s: only people may change mint's config", path)
			}
		}
	}
	commits, err := s.repo.Log(ctx, from, head)
	if err != nil {
		return err
	}
	for _, c := range commits {
		if err := core.CheckCommitMessage(c.Message); err != nil {
			return fmt.Errorf("the agent's commit %s: %w", c.SHA, err)
		}
	}
	return nil
}
