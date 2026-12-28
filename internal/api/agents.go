package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/lasselundstenjensen/mint/internal/config"
	"github.com/lasselundstenjensen/mint/internal/core"
)

// agentSetup is how an agent is configured.
type agentSetup struct {
	config.Agent
	prompt string // the content of its prompt file
}

// hash tells this setup from any other (R-AGT-03).
func (a agentSetup) hash() (string, error) {
	data, err := json.Marshal(a.Agent)
	return fmt.Sprintf("%x", sha256.Sum256(append(data, a.prompt...))), err
}

// agentWithRole is the first agent with this role in agents.yaml at the tip
// of branch. A PR is worked on by the agents of the branch it targets, so
// it cannot change the agent that reviews it (ADR 0011).
func (s *Service) agentWithRole(ctx context.Context, branch, role string) (agentSetup, error) {
	agents, prompts, err := config.ParseAgents(func(name string) ([]byte, error) {
		data, err := s.repo.ReadFile(ctx, branch, config.Dir+"/"+name)
		if errors.Is(err, core.ErrNotFound) {
			return nil, nil
		}
		return data, err
	})
	if err != nil {
		return agentSetup{}, err
	}
	for _, a := range agents.Agents {
		if a.Role == role {
			return agentSetup{a, string(prompts[a.Prompt])}, nil
		}
	}
	return agentSetup{}, fmt.Errorf("%s/%s on %s lists no %s: add one", config.Dir, config.AgentsFile, branch, role)
}
