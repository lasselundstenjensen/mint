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
	want := Agent{Name: "reviewer", Role: "reviewer", Version: "1", Model: "claude-opus-5-6", Prompt: "reviewer.md", MaxMinutes: 20}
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
		"unknown key":     {"max_minutes: 20", "max_hours: 1", "field max_hours not found"},
	} {
		f := with(AgentsFile, "agents:\n"+strings.Replace(reviewerYAML, c.old, c.new, 1))
		f["reviewer.md"] = []byte("Review this.\n")
		if _, err := Parse(f); !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want a config error containing %q", name, err, c.want)
		}
	}
}

// TestMigrateReviewer is the step from layout 3 to 4. It adds the default
// reviewer, and leaves files with those names alone if there are any.
//
//	in .mint/ at layout 3       after the step
//	neither file            →   agents.yaml with the reviewer, and reviewer.md
//	the user's own files    →   unchanged
func TestMigrateReviewer(t *testing.T) {
	eval.Rule(t, "E-NF-02")
	layout3 := Files{ConfigFile: []byte("layout: 3\nbackend: local\n")}
	got, err := addReviewer(layout3.Clone())
	if err != nil || string(got[ConfigFile]) != "layout: 4\nbackend: local\n" ||
		string(got[AgentsFile]) != string(layout4Agents) || string(got["reviewer.md"]) != string(defaultReviewer) {
		t.Errorf("no agents before: %v, %v", got.Names(), err)
	}
	layout3[AgentsFile], layout3["reviewer.md"] = []byte("agents: []\n"), []byte("Mine.\n")
	got, err = addReviewer(layout3.Clone())
	if err != nil || string(got[AgentsFile]) != "agents: []\n" || string(got["reviewer.md"]) != "Mine.\n" {
		t.Errorf("own files: %q, %q, %v, want them unchanged", got[AgentsFile], got["reviewer.md"], err)
	}
}

// TestMigrateWriters is the step from layout 4 to 5. It adds the default
// author and fixer to agents.yaml, unless that would undo a choice of the
// user.
//
//	agents.yaml at layout 4          after the step
//	the reviewer, maybe changed  →   author and fixer added, with their prompts
//	an author of their own       →   unchanged
//	a list that cannot grow      →   unchanged
//	no agents, or no file        →   unchanged
func TestMigrateWriters(t *testing.T) {
	eval.Rule(t, "E-NF-02")
	reviewer := strings.Replace(string(layout4Agents), "max_minutes: 20", "max_minutes: 5", 1)
	own := strings.Replace(reviewer, "role: reviewer", "role: author", 1)
	for name, c := range map[string]struct {
		agents string // empty: no file
		added  bool
	}{
		"reviewer":   {reviewer, true},
		"no newline": {strings.TrimSpace(reviewer), true},
		"own author": {own, false},
		"one line":   {`agents: [{name: r, role: reviewer, version: "1", model: m, prompt: reviewer.md, max_minutes: 5}]`, false},
		"no agents":  {"agents: []\n", false},
		"no file":    {"", false},
	} {
		layout4 := Files{ConfigFile: []byte("layout: 4\nbackend: local\n"), "reviewer.md": defaultReviewer, "fixer.md": []byte("Mine.\n")}
		if c.agents != "" {
			layout4[AgentsFile] = []byte(c.agents)
		}
		got, err := addWriters(layout4.Clone())
		if err != nil || string(got[ConfigFile]) != "layout: 5\nbackend: local\n" || string(got["fixer.md"]) != "Mine.\n" {
			t.Errorf("%s: %q, %v", name, got, err)
			continue
		}
		want, prompt := c.agents, ""
		if c.added {
			want, prompt = reviewer+string(layout5Agents), string(defaultAuthor)
		}
		if string(got[AgentsFile]) != want || string(got["author.md"]) != prompt {
			t.Errorf("%s: agents.yaml is now\n%s\nand author.md %q", name, got[AgentsFile], got["author.md"])
		}
	}
}
