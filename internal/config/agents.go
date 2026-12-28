package config

import (
	"slices"
	"strings"
)

// Agents is `.mint/agents.yaml`: the agents that mint runs (R-AGT-14, ADR
// 0011). Without the file there are none.
type Agents struct {
	Agents []Agent `yaml:"agents"`
}

// Agent is one agent. A run that passes a limit is stopped.
type Agent struct {
	Name       string  `yaml:"name" json:"name"`
	Role       string  `yaml:"role" json:"role"`
	Version    string  `yaml:"version" json:"version"` // raise it when the agent changes
	Model      string  `yaml:"model" json:"model"`
	Prompt     string  `yaml:"prompt" json:"prompt"` // a file in .mint/
	MaxMinutes int     `yaml:"max_minutes" json:"max_minutes"`
	MaxUSD     float64 `yaml:"max_usd" json:"max_usd"`
}

// Roles are the valid values of an agent's role (R-AGT-01).
var Roles = []string{"orchestrator", "architect", "author", "reviewer", "fixer"}

// mintName is the name mint lands and commits under.
const mintName = "mint"

// ParseAgents parses agents.yaml as Parse does, and returns it with the
// prompt files it names. read returns nil for a file that is not there.
func ParseAgents(read func(name string) ([]byte, error)) (Agents, Files, error) {
	var a Agents
	data, err := read(AgentsFile)
	if err != nil || data == nil {
		return a, nil, err
	}
	if err := decode(Files{AgentsFile: data}, AgentsFile, &a, true); err != nil {
		return a, nil, err
	}
	prompts := Files{}
	for _, x := range a.Agents {
		if prompts[x.Prompt], err = read(x.Prompt); err != nil {
			return a, nil, err
		}
	}
	return a, prompts, a.validate(prompts)
}

// validate checks the agents; f holds their prompt files. The form of a
// name is checked where names become identities, by core.NewAgent.
func (a Agents) validate(f Files) error {
	seen := map[string]bool{}
	for _, x := range a.Agents {
		switch {
		case x.Name == "":
			return configErr(AgentsFile, "an agent has no name")
		case x.Name == mintName:
			return configErr(AgentsFile, "agent name %q is taken by mint itself: use another", x.Name)
		case seen[x.Name]:
			return configErr(AgentsFile, "agent %q is listed twice", x.Name)
		case !slices.Contains(Roles, x.Role):
			return configErr(AgentsFile, "agent %q: unknown role %q: use one of %s", x.Name, x.Role, strings.Join(Roles, ", "))
		case !oneWord(x.Version):
			return configErr(AgentsFile, "agent %q: version %q: use a value without spaces", x.Name, x.Version)
		case !oneWord(x.Model):
			return configErr(AgentsFile, "agent %q: model %q: use a model ID", x.Name, x.Model)
		case f[x.Prompt] == nil:
			return configErr(AgentsFile, "agent %q: prompt file %s/%s is missing", x.Name, Dir, x.Prompt)
		case x.MaxMinutes <= 0:
			return configErr(AgentsFile, "agent %q: max_minutes is %d: use more than 0", x.Name, x.MaxMinutes)
		case !(x.MaxUSD > 0):
			return configErr(AgentsFile, "agent %q: max_usd is %v: use more than 0", x.Name, x.MaxUSD)
		}
		seen[x.Name] = true
	}
	return nil
}

func oneWord(s string) bool { return s != "" && !strings.ContainsAny(s, " \t\n") }
