package api

import (
	"context"
	"fmt"
	"strings"

	"github.com/lasselundstenjensen/mint/internal/config"
	"github.com/lasselundstenjensen/mint/internal/core"
)

// checkAgentCommits reports why mint may not take the commits an agent made
// on top of from: they rewrite history, change mint's own config (R-AGT-08),
// lack a proper message (R-AGT-04) or hold a secret (R-AGT-10).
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
		if err := s.checkNoSecret(ctx, c); err != nil {
			return err
		}
	}
	return nil
}

// checkNoSecret reports a secret in a commit's message or in a line it adds.
// Each commit counts: a secret that a later commit removes stays in history.
func (s *Service) checkNoSecret(ctx context.Context, c core.Commit) error {
	if kind := core.FindSecret(c.Message); kind != "" {
		return fmt.Errorf("the message of the agent's commit %s holds %s", c.SHA, kind)
	}
	patch, err := s.repo.Diff(ctx, c.SHA+"^", c.SHA, 0)
	if err != nil {
		return err
	}
	files, err := core.ParseDiff(patch)
	if err != nil {
		return err
	}
	for _, f := range files {
		for _, h := range f.Hunks {
			for _, l := range h.Lines {
				if kind := core.FindSecret(l.Text); l.Kind == core.LineAdded && kind != "" {
					return fmt.Errorf("the agent's commit %s adds %s in %s line %d", c.SHA, kind, f.NewPath, l.New)
				}
			}
		}
	}
	return nil
}
