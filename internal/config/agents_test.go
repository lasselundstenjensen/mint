package config

import (
	"errors"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

const reviewerYAML = `  - name: reviewer
    role: reviewer
    version: "1"
    model: claude-opus-5-6
    prompt: reviewer.md
    max_minutes: 20
    max_usd: 5
`

// TestAgents reads the agents of a repository (R-AGT-14).
//
//	.mint/agents.yaml                    Set.Agents
//	missing                          →   none
//	reviewer, with its prompt file   →   the reviewer
func TestAgents(t *testing.T) {
	eval.Rule(t, "E-MODE-03")
	none := Defaults()
	delete(none, AgentsFile)
	if s, err := Parse(none); err != nil || len(s.Agents.Agents) != 0 {
		t.Errorf("no agents.yaml: %+v, %v, want no agents", s, err)
	}
	f := with(AgentsFile, "agents:\n"+reviewerYAML)
	f["reviewer.md"] = []byte("Review this.\n")
	s, err := Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	want := Agent{Name: "reviewer", Role: "reviewer", Version: "1", Model: "claude-opus-5-6", Prompt: "reviewer.md", MaxMinutes: 20, MaxUSD: 5}
	if len(s.Agents.Agents) != 1 || s.Agents.Agents[0] != want {
		t.Errorf("agents: %+v, want %+v", s.Agents.Agents, want)
	}
}

// TestInvalidAgentsAreRejected changes one thing in a valid file at a time.
func TestInvalidAgentsAreRejected(t *testing.T) {
	eval.Rule(t, "E-MODE-03")
	for name, c := range map[string]struct{ old, new, want string }{
		"no name":         {"name: reviewer", `name: ""`, "an agent has no name"},
		"mint's name":     {"name: reviewer", "name: mint", `agent name "mint" is taken by mint itself`},
		"same name twice": {reviewerYAML, reviewerYAML + reviewerYAML, `agent "reviewer" is listed twice`},
		"unknown role":    {"role: reviewer", "role: boss", `agent "reviewer": unknown role "boss": use one of orchestrator, architect, author, reviewer, fixer`},
		"no version":      {`version: "1"`, `version: ""`, `agent "reviewer": version ""`},
		"spaced version":  {`version: "1"`, `version: "1 beta"`, `agent "reviewer": version "1 beta"`},
		"no model":        {"model: claude-opus-5-6", `model: ""`, `agent "reviewer": model ""`},
		"no prompt file":  {"prompt: reviewer.md", "prompt: other.md", `agent "reviewer": prompt file .mint/other.md is missing`},
		"no time limit":   {"max_minutes: 20", "max_minutes: 0", `agent "reviewer": max_minutes is 0: use more than 0`},
		"no cost limit":   {"max_usd: 5", "max_usd: -1", `agent "reviewer": max_usd is -1: use more than 0`},
		"unknown key":     {"max_usd: 5", "max_eur: 5", "field max_eur not found"},
	} {
		f := with(AgentsFile, "agents:\n"+strings.Replace(reviewerYAML, c.old, c.new, 1))
		f["reviewer.md"] = []byte("Review this.\n")
		if _, err := Parse(f); !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want a config error containing %q", name, err, c.want)
		}
	}
}

// TestMigrateAgents is the step from layout 3 to 4. It adds the default
// reviewer, and leaves files with those names alone if there are any.
//
//	in .mint/ at layout 3       after the step
//	neither file            →   the default agents.yaml and reviewer.md
//	the user's own files    →   unchanged
func TestMigrateAgents(t *testing.T) {
	eval.Rule(t, "E-NF-02")
	layout3 := Files{ConfigFile: []byte("layout: 3\nbackend: local\n")}
	got, err := addAgents(layout3.Clone())
	if err != nil || string(got[ConfigFile]) != "layout: 4\nbackend: local\n" ||
		string(got[AgentsFile]) != string(defaultAgents) || string(got["reviewer.md"]) != string(defaultReviewer) {
		t.Errorf("no agents before: %v, %v", got.Names(), err)
	}
	layout3[AgentsFile], layout3["reviewer.md"] = []byte("agents: []\n"), []byte("Mine.\n")
	got, err = addAgents(layout3.Clone())
	if err != nil || string(got[AgentsFile]) != "agents: []\n" || string(got["reviewer.md"]) != "Mine.\n" {
		t.Errorf("own files: %q, %q, %v, want them unchanged", got[AgentsFile], got["reviewer.md"], err)
	}
}
