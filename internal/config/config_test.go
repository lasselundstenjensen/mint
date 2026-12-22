package config

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

func TestDefaultsParse(t *testing.T) {
	eval.Rule(t, "E-CLI-04")
	s, err := Parse(Defaults())
	if err != nil {
		t.Fatal(err)
	}
	if s.Config.Layout != Layout || s.Config.Backend != "local" {
		t.Fatalf("config: %+v", s.Config)
	}
	if s.Policy.RequiredApprovals != 1 || s.Policy.AgentApprovalsCount || s.Policy.AllowSelfApproval {
		t.Fatalf("default policy is not R-POL-04: %+v", s.Policy)
	}
	if !s.Labels.Has(FactoryLabel) {
		t.Fatal("factory label missing")
	}
	for _, n := range Defaults().Names() {
		if strings.Contains(strings.ToLower(n), "eval") {
			t.Errorf("mint init must not write eval files into a managed repo: %s", n) // E-HAR-06
		}
	}
}

func with(name, content string) Files {
	f := Defaults()
	f[name] = []byte(content)
	return f
}

// TestInvalidConfigIsRejected covers R-MODE-06 for the files M1 creates.
func TestInvalidConfigIsRejected(t *testing.T) {
	eval.Rule(t, "E-ISS-03")
	cases := map[string]struct {
		files Files
		want  string
	}{
		"unknown backend":  {with(ConfigFile, fmt.Sprintf("layout: %d\nbackend: gitlab\n", Layout)), `unknown backend "gitlab": use one of local, github`},
		"unknown key":      {with(ConfigFile, fmt.Sprintf("layout: %d\nbackend: local\ncolour: red\n", Layout)), "field colour not found"},
		"bad yaml":         {with(ConfigFile, "layout: [\n"), "not valid YAML"},
		"no layout":        {with(ConfigFile, "backend: local\n"), "layout must be a positive number"},
		"negative approve": {with(PolicyFile, "required_approvals: -1\n"), "required_approvals is -1"},
		"wrong type":       {with(PolicyFile, "allow_self_approval: maybe\n"), "policy.yaml"},
		"no factory":       {with(LabelsFile, "labels:\n  - name: bug\n"), `built-in label "factory" is missing`},
		"dup label":        {with(LabelsFile, "labels:\n  - name: factory\n  - name: factory\n"), "listed twice"},
		"space in label":   {with(LabelsFile, "labels:\n  - name: factory\n  - name: good first\n"), "whitespace"},
		"no labels file":   {func() Files { f := Defaults(); delete(f, LabelsFile); return f }(), "labels.yaml: missing: run mint init"},
	}
	for name, c := range cases {
		_, err := Parse(c.files)
		if err == nil || !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want config error containing %q", name, err, c.want)
		}
	}
	// No policy file: the default policy applies (R-POL-04).
	f := Defaults()
	delete(f, PolicyFile)
	if s, err := Parse(f); err != nil || s.Policy.RequiredApprovals != 1 {
		t.Fatalf("no policy file: %+v %v", s, err)
	}
}

func TestCheckLayout(t *testing.T) {
	eval.Rule(t, "E-NF-02")
	cases := map[string]struct {
		files Files
		err   error
		want  string
	}{
		"none":  {Files{}, ErrNotSetUp, "run mint init"},
		"newer": {with(ConfigFile, "layout: 99\nbackend: local\n"), ErrTooNew, "upgrade mint"},
	}
	for name, c := range cases {
		err := CheckLayout(c.files)
		if !errors.Is(err, c.err) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if err := checkLayout(Defaults(), Layout+1); !errors.Is(err, ErrTooOld) || !strings.Contains(err.Error(), "run mint init to migrate") {
		t.Errorf("older: got %v", err)
	}
	if err := CheckLayout(Defaults()); err != nil {
		t.Fatal(err)
	}
}

func TestPlan(t *testing.T) {
	eval.Rule(t, "E-NF-02")
	step := func(n int) Step {
		return Step{From: n, Title: "x", Apply: func(f Files) (Files, error) { return f, nil }}
	}
	m := Migrator{Layout: 4, Steps: []Step{step(3), step(1), step(2)}}
	plan, err := m.Plan(1)
	if err != nil || len(plan) != 3 || plan[0].From != 1 || plan[2].From != 3 {
		t.Fatalf("plan: %+v %v", plan, err)
	}
	if _, err := (Migrator{Layout: 3, Steps: []Step{step(1)}}).Plan(1); err == nil {
		t.Fatal("a missing step must be an error")
	}
	if _, err := m.Plan(5); !errors.Is(err, ErrTooNew) {
		t.Fatalf("newer layout: %v", err)
	}
	if p, err := m.Plan(4); err != nil || len(p) != 0 {
		t.Fatalf("current layout: %v %v", p, err)
	}
}

// TestParsePolicy: a policy file read from a commit is checked as strictly
// as the working tree's, and a missing one gives the default (R-POL-03).
func TestParsePolicy(t *testing.T) {
	eval.Rule(t, "E-POL-02")
	if p, err := ParsePolicy(nil); err != nil || p.RequiredApprovals != 1 || p.AgentApprovalsCount {
		t.Errorf("no file: %+v %v, want the default", p, err)
	}
	if p, err := ParsePolicy([]byte("required_approvals: 2\n")); err != nil || p.RequiredApprovals != 2 {
		t.Errorf("two approvals: %+v %v", p, err)
	}
	for _, bad := range []string{"required_approvals: -1\n", "colour: red\n"} {
		if _, err := ParsePolicy([]byte(bad)); !errors.Is(err, ErrConfig) {
			t.Errorf("%q: %v, want a config error", bad, err)
		}
	}
}
