package config

import (
	_ "embed"
	"fmt"
	"strings"
)

// reviewerPrompt is the prompt file of the default reviewer.
const reviewerPrompt = "reviewer.md"

// The files `mint init` writes, kept as plain files next to this code so
// they are easy to edit and review.
var (
	//go:embed defaults/config.yaml
	defaultConfig []byte
	//go:embed defaults/policy.yaml
	defaultPolicy []byte
	//go:embed defaults/labels.yaml
	defaultLabels []byte
	//go:embed defaults/agents.yaml
	defaultAgents []byte
	//go:embed defaults/reviewer.md
	defaultReviewer []byte
	// layout2Policy is what the step to layout 2 appends to policy.yaml;
	// defaults/policy.yaml ends with the same text.
	//go:embed migrations/layout2-policy.yaml
	layout2Policy []byte
	// layout3Policy is what the step to layout 3 appends.
	//go:embed migrations/layout3-policy.yaml
	layout3Policy []byte
)

// Defaults returns the files `mint init` writes into a repository that has
// no `.mint/` yet, at the current layout (R-CLI-05). They contain no eval
// files: evals live only in mint's own repository (R-EVAL-09).
func Defaults() Files {
	return Files{
		ConfigFile:     defaultConfig,
		PolicyFile:     defaultPolicy,
		LabelsFile:     defaultLabels,
		AgentsFile:     defaultAgents,
		reviewerPrompt: defaultReviewer,
	}.Clone()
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

// DefaultMigrator migrates to this build's Layout. Add a step here for
// every layout bump.
func DefaultMigrator() Migrator {
	return Migrator{Layout: Layout, Steps: []Step{
		{From: 1, Title: "Add critical areas, default owners and the agent confidence threshold to policy.yaml.", Apply: addCriticalAreas},
		{From: 2, Title: "Add pre-land checks to policy.yaml.", Apply: addPreLandChecks},
		{From: 3, Title: "Add the reviewer agent in agents.yaml and its prompt in reviewer.md.", Apply: addAgents},
	}}
}

// addCriticalAreas is the step from layout 1 to 2. It appends the new
// policy keys with their defaults and keeps everything the user wrote.
func addCriticalAreas(f Files) (Files, error) {
	return appendPolicy(f, 1, layout2Policy)
}

// addPreLandChecks is the step from layout 2 to 3: it appends
// pre_land_checks, empty, and keeps everything the user wrote.
func addPreLandChecks(f Files) (Files, error) {
	return appendPolicy(f, 2, layout3Policy)
}

// addAgents is the step from layout 3 to 4: it adds the default agents,
// unless the user has files with those names.
func addAgents(f Files) (Files, error) {
	if err := bumpLayout(f, 3); err != nil {
		return nil, err
	}
	for name, content := range map[string][]byte{AgentsFile: defaultAgents, reviewerPrompt: defaultReviewer} {
		if _, exists := f[name]; !exists {
			f[name] = content
		}
	}
	return f, nil
}

// bumpLayout changes the layout in config.yaml from from to from+1.
func bumpLayout(f Files, from int) error {
	cfg := string(f[ConfigFile])
	old, next := fmt.Sprintf("layout: %d\n", from), fmt.Sprintf("layout: %d\n", from+1)
	if !strings.Contains(cfg, old) {
		return configErr(ConfigFile, "expected %s", strings.TrimSpace(old))
	}
	f[ConfigFile] = []byte(strings.Replace(cfg, old, next, 1))
	return nil
}

// appendPolicy bumps the layout and appends text to policy.yaml, if there
// is one.
func appendPolicy(f Files, from int, text []byte) (Files, error) {
	if err := bumpLayout(f, from); err != nil {
		return nil, err
	}
	policy, ok := f[PolicyFile]
	if !ok {
		return f, nil // no policy file: the defaults already apply
	}
	if len(policy) > 0 && policy[len(policy)-1] != '\n' {
		policy = append(policy, '\n')
	}
	f[PolicyFile] = append(policy, text...)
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
