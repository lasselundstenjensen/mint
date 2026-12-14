package config

import (
	"fmt"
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
`),
		LabelsFile: []byte(`# Labels that issues may carry (R-ISS-05). Add your own below.
# The label factory is built in and cannot be removed (R-ISS-06).
labels:
  - name: factory
    description: Let the mint factory work on this issue (mint run).
`),
	}
}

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

// DefaultMigrator migrates to this build's Layout. Layout 1 is the first,
// so there are no steps yet; add one here for every layout bump.
func DefaultMigrator() Migrator {
	return Migrator{Layout: Layout}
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
