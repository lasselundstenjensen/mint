package config

import (
	"fmt"
	"strings"
)

// Defaults returns the files `mint init` writes into a repository that has
// no `.mint/` yet, at the current layout (R-CLI-05). They contain no eval
// files: evals live only in mint's own repository (R-EVAL-09).
func Defaults() Files {
	return Files{
		ConfigFile: []byte(fmt.Sprintf(`# mint configuration. Edit by hand; changes go through a PR (R-MODE-04).

# Layout version of the files in .mint/. Written by mint init; do not edit.
layout: %d

# Where issues, PRs and reviews are kept: local (refs in this repository)
# or github.
backend: local
`, Layout)),
		PolicyFile: []byte(`# Merge policy (R-POL-01). Changes to this file are judged under the
# policy at the PR's base (R-POL-03).

# Human approvals of the current revision needed before a PR can land.
required_approvals: 1

# Whether approvals by agents count towards required_approvals.
agent_approvals_count: false

# Whether the author of a PR may approve it.
allow_self_approval: false

# Checks that must pass before a PR can land.
required_checks: []
` + criticalAreasYAML),
		LabelsFile: []byte(`# Labels that issues may carry (R-ISS-05). Add your own below.
# The label factory is built in and cannot be removed (R-ISS-06).
labels:
  - name: factory
    description: Let the mint factory work on this issue (mint run).
`),
	}
}

// criticalAreasYAML is the escalation part of the default policy.yaml,
// new in layout 2.
const criticalAreasYAML = `
# Critical areas (R-REV-11): an agent reviewer escalates every PR that
# touches one of these paths to a human (R-REV-08). Paths are globs; **
# matches any number of directories. Owners are the email addresses of
# the people who resolve the escalation; default_owners covers areas that
# name none. With no owner, any human may resolve it.
critical_areas:
  - name: mint config
    paths: [".mint/**"]
  - name: CI workflows
    paths: [".github/workflows/**"]
  # Examples; adjust the paths to this repository and uncomment:
  # - name: security and auth
  #   paths: ["internal/auth/**"]
  #   owners: [security-lead@example.com]
  # - name: secrets handling
  #   paths: ["**/secrets/**"]
  # - name: data migrations and schema changes
  #   paths: ["migrations/**"]
  # - name: public API
  #   paths: ["api/**"]
  # - name: dependencies
  #   paths: ["go.mod", "go.sum", "package.json"]
default_owners: []

# An agent reviewer less confident than this (0 to 1) escalates (R-REV-08).
confidence_threshold: 0.7
`

// Step migrates `.mint/` from layout From to From+1 (R-NF-06). Apply gets a
// copy of the files and returns the files of the next layout; it must not
// touch anything else, so a failed step changes nothing.
type Step struct {
	From  int
	Title string // describes the change, used in the step's commit message
	Apply func(Files) (Files, error)
}

// Migrator holds the target layout and the steps that lead to it.
type Migrator struct {
	Layout int
	Steps  []Step
}

// DefaultMigrator migrates to this build's Layout. Add a step here for
// every layout bump.
func DefaultMigrator() Migrator {
	return Migrator{Layout: Layout, Steps: []Step{
		{From: 1, Title: "Add critical areas, default owners and the agent confidence threshold to policy.yaml.", Apply: addCriticalAreas},
	}}
}

// addCriticalAreas is the step from layout 1 to 2. It appends the new
// policy keys with their defaults and keeps everything the user wrote.
func addCriticalAreas(f Files) (Files, error) {
	cfg := string(f[ConfigFile])
	if !strings.Contains(cfg, "layout: 1\n") {
		return nil, configErr(ConfigFile, "expected layout: 1")
	}
	f[ConfigFile] = []byte(strings.Replace(cfg, "layout: 1\n", "layout: 2\n", 1))
	policy, ok := f[PolicyFile]
	if !ok {
		return f, nil // no policy file: the defaults already apply
	}
	if len(policy) > 0 && policy[len(policy)-1] != '\n' {
		policy = append(policy, '\n')
	}
	f[PolicyFile] = append(policy, criticalAreasYAML...)
	return f, nil
}

// Plan returns the steps that take layout from to m.Layout, in order, or an
// error when a step is missing or the layout is newer than m.Layout.
func (m Migrator) Plan(from int) ([]Step, error) {
	if from > m.Layout {
		return nil, fmt.Errorf("%w: %s/%s has layout %d, this mint supports up to %d: upgrade mint", ErrTooNew, Dir, ConfigFile, from, m.Layout)
	}
	var plan []Step
	for n := from; n < m.Layout; n++ {
		found := false
		for _, s := range m.Steps {
			if s.From == n {
				plan = append(plan, s)
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("no migration from layout %d to %d: this is a bug in mint, please report it", n, n+1)
		}
	}
	return plan, nil
}
