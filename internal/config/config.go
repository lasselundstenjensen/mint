// Package config reads and checks the committed files in `.mint/`:
// config.yaml, policy.yaml, labels.yaml and agents.yaml (R-CLI-05,
// R-MODE-02, R-POL-01, R-ISS-05, R-AGT-14). Files are edited by hand (R-MODE-04); mint only creates them
// and migrates them between layout versions (R-NF-05, R-NF-06).
//
// The package works on the file contents only. Reading and writing the
// working tree and committing are the caller's job.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"go.yaml.in/yaml/v3"
)

// Dir is the directory, relative to the repository root, that holds mint's
// committed files.
const Dir = ".mint"

// File names inside Dir.
const (
	ConfigFile = "config.yaml"
	PolicyFile = "policy.yaml"
	LabelsFile = "labels.yaml"
	AgentsFile = "agents.yaml"
)

// Layout is the `.mint/` layout version this build of mint reads and writes
// (R-NF-05). Raise it, and add a Step, whenever the files change in a way
// an older mint would misread.
const Layout = 3

// FactoryLabel is built in: it always exists and marks an issue for
// `mint run` (R-ISS-06).
const FactoryLabel = "factory"

// Backends are the valid values of `backend` (R-MODE-01).
var Backends = []string{"local", "github"}

// ErrConfig is wrapped by every error about the content of `.mint/`.
var ErrConfig = errors.New("invalid mint config")

func configErr(file, format string, a ...any) error {
	return fmt.Errorf("%w: %s/%s: %s", ErrConfig, Dir, file, fmt.Sprintf(format, a...))
}

// Config is `.mint/config.yaml`.
type Config struct {
	Layout  int    `yaml:"layout"`
	Backend string `yaml:"backend"`
}

// Policy is `.mint/policy.yaml`: the merge policy (R-POL-01, R-POL-02). Its
// defaults are R-POL-04.
type Policy struct {
	RequiredApprovals   int      `yaml:"required_approvals"`
	AgentApprovalsCount bool     `yaml:"agent_approvals_count"`
	AllowSelfApproval   bool     `yaml:"allow_self_approval"`
	RequiredChecks      []string `yaml:"required_checks"`
	// CriticalAreas are paths where an agent reviewer must escalate to a
	// human (R-REV-08, R-REV-11). Owners resolve the escalation;
	// DefaultOwners do for areas that name none.
	CriticalAreas []CriticalArea `yaml:"critical_areas"`
	DefaultOwners []string       `yaml:"default_owners"`
	// ConfidenceThreshold: an agent reviewer less confident than this, on a
	// scale from 0 to 1, escalates (R-REV-08 c).
	ConfidenceThreshold float64 `yaml:"confidence_threshold"`
	// PreLandChecks run on the rebased result before the target moves
	// (R-MRG-10, ADR 0006 step 4).
	PreLandChecks []PreLandCheck `yaml:"pre_land_checks"`
}

// PreLandCheck is a named shell command; it passes when it exits 0.
type PreLandCheck struct {
	Name string `yaml:"name"`
	Run  string `yaml:"run"`
}

// CriticalArea is a named set of path globs (with ** for any depth) and the
// email addresses of the people who own them.
type CriticalArea struct {
	Name   string   `yaml:"name"`
	Paths  []string `yaml:"paths"`
	Owners []string `yaml:"owners"`
}

// Label is one allowed issue label (R-ISS-05).
type Label struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

// Labels is `.mint/labels.yaml`.
type Labels struct {
	Labels []Label `yaml:"labels"`
}

// Has reports whether name is an allowed label.
func (l Labels) Has(name string) bool {
	for _, x := range l.Labels {
		if x.Name == name {
			return true
		}
	}
	return false
}

// Set is the parsed content of `.mint/`.
type Set struct {
	Config Config
	Policy Policy
	Labels Labels
	Agents Agents
}

// Files maps a file name inside `.mint/` to its content.
type Files map[string][]byte

// Names returns the file names in order.
func (f Files) Names() []string {
	var out []string
	for n := range f {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Clone returns a copy that shares no slices with f.
func (f Files) Clone() Files {
	out := Files{}
	for n, b := range f {
		out[n] = append([]byte(nil), b...)
	}
	return out
}

// LayoutOf returns the layout version recorded in config.yaml, or 0 when
// there is no config.yaml (mint was never set up).
func LayoutOf(f Files) (int, error) {
	data, ok := f[ConfigFile]
	if !ok {
		return 0, nil
	}
	var probe struct {
		Layout int `yaml:"layout"`
	}
	if err := yaml.Unmarshal(data, &probe); err != nil {
		return 0, configErr(ConfigFile, "not valid YAML: %v", err)
	}
	if probe.Layout < 1 {
		return 0, configErr(ConfigFile, "layout must be a positive number: fix it by hand or restore the file from git")
	}
	return probe.Layout, nil
}

// ErrNotSetUp, ErrTooNew and ErrTooOld describe a layout mint cannot use
// as it is (R-NF-05).
var (
	ErrNotSetUp = errors.New("mint is not set up in this repository")
	ErrTooNew   = errors.New("layout is newer than this mint")
	ErrTooOld   = errors.New("layout is older than this mint")
)

// CheckLayout refuses files whose layout this build cannot use directly.
// Every command except `mint init` calls it before doing anything else.
func CheckLayout(f Files) error { return checkLayout(f, Layout) }

func checkLayout(f Files, layout int) error {
	n, err := LayoutOf(f)
	switch {
	case err != nil:
		return err
	case n == 0:
		return fmt.Errorf("%w: run mint init", ErrNotSetUp)
	case n > layout:
		return fmt.Errorf("%w: %s/%s has layout %d, this mint supports up to %d: upgrade mint", ErrTooNew, Dir, ConfigFile, n, layout)
	case n < layout:
		return fmt.Errorf("%w: %s/%s has layout %d, this mint needs %d: run mint init to migrate it", ErrTooOld, Dir, ConfigFile, n, layout)
	}
	return nil
}

// Parse checks the layout and parses every file strictly: unknown keys,
// wrong types and invalid values are errors (R-MODE-06).
func Parse(f Files) (*Set, error) {
	if err := CheckLayout(f); err != nil {
		return nil, err
	}
	var s Set
	if err := decode(f, ConfigFile, &s.Config, true); err != nil {
		return nil, err
	}
	s.Policy = DefaultPolicy()
	if err := decode(f, PolicyFile, &s.Policy, false); err != nil {
		return nil, err
	}
	if err := decode(f, LabelsFile, &s.Labels, true); err != nil {
		return nil, err
	}
	if err := decode(f, AgentsFile, &s.Agents, false); err != nil {
		return nil, err
	}
	if err := s.validate(); err != nil {
		return nil, err
	}
	if err := s.Agents.validate(f); err != nil {
		return nil, err
	}
	return &s, nil
}

// ParsePolicy parses the content of a policy.yaml as Parse does. A nil
// data means there is no policy file, so DefaultPolicy applies.
func ParsePolicy(data []byte) (Policy, error) {
	p := DefaultPolicy()
	if data == nil {
		return p, nil
	}
	if err := decode(Files{PolicyFile: data}, PolicyFile, &p, false); err != nil {
		return Policy{}, err
	}
	if err := p.validate(); err != nil {
		return Policy{}, err
	}
	return p, nil
}

func decode(f Files, name string, v any, required bool) error {
	data, ok := f[name]
	if !ok {
		if required {
			return configErr(name, "missing: run mint init to recreate it")
		}
		return nil
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return configErr(name, "%v", strings.TrimPrefix(err.Error(), "yaml: "))
	}
	return nil
}

func (s *Set) validate() error {
	valid := false
	for _, b := range Backends {
		valid = valid || s.Config.Backend == b
	}
	if !valid {
		return configErr(ConfigFile, "unknown backend %q: use one of %s", s.Config.Backend, strings.Join(Backends, ", "))
	}
	if err := s.Policy.validate(); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, l := range s.Labels.Labels {
		switch {
		case l.Name == "":
			return configErr(LabelsFile, "a label has no name")
		case strings.ContainsAny(l.Name, " \t\n,"):
			return configErr(LabelsFile, "label %q contains whitespace or a comma", l.Name)
		case seen[l.Name]:
			return configErr(LabelsFile, "label %q is listed twice", l.Name)
		}
		seen[l.Name] = true
	}
	if !seen[FactoryLabel] {
		return configErr(LabelsFile, "the built-in label %q is missing: add it back", FactoryLabel)
	}
	return nil
}

func (p Policy) validate() error {
	if p.RequiredApprovals < 0 {
		return configErr(PolicyFile, "required_approvals is %d: use 0 or more", p.RequiredApprovals)
	}
	if p.ConfidenceThreshold < 0 || p.ConfidenceThreshold > 1 {
		return configErr(PolicyFile, "confidence_threshold is %v: use a number from 0 to 1", p.ConfidenceThreshold)
	}
	if err := checkOwners(p.DefaultOwners); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, c := range p.PreLandChecks {
		switch {
		case strings.TrimSpace(c.Name) == "":
			return configErr(PolicyFile, "a pre-land check has no name")
		case strings.TrimSpace(c.Run) == "":
			return configErr(PolicyFile, "pre-land check %q has no run command", c.Name)
		case seen[c.Name]:
			return configErr(PolicyFile, "pre-land check %q is listed twice", c.Name)
		}
		seen[c.Name] = true
	}
	for _, a := range p.CriticalAreas {
		switch {
		case a.Name == "":
			return configErr(PolicyFile, "a critical area has no name")
		case len(a.Paths) == 0:
			return configErr(PolicyFile, "critical area %q has no paths", a.Name)
		}
		for _, g := range a.Paths {
			if !doublestar.ValidatePattern(g) {
				return configErr(PolicyFile, "critical area %q: bad path pattern %q", a.Name, g)
			}
		}
		if err := checkOwners(a.Owners); err != nil {
			return err
		}
	}
	return nil
}

// checkOwners accepts email addresses only: owners are people, named by the
// email of their git identity.
func checkOwners(owners []string) error {
	for _, o := range owners {
		if !strings.Contains(o, "@") || strings.ContainsAny(o, " \t") {
			return configErr(PolicyFile, "owner %q is not an email address", o)
		}
	}
	return nil
}

// DefaultPolicy is R-POL-04: one human approval, agent approvals advisory,
// no self-approval.
func DefaultPolicy() Policy {
	return Policy{
		RequiredApprovals: 1,
		RequiredChecks:    []string{},
		CriticalAreas: []CriticalArea{
			{Name: "mint config", Paths: []string{".mint/**"}},
			{Name: "CI workflows", Paths: []string{".github/workflows/**"}},
		},
		DefaultOwners:       []string{},
		ConfidenceThreshold: 0.7,
		PreLandChecks:       []PreLandCheck{},
	}
}

// TouchedArea is a critical area that a change touches.
type TouchedArea struct {
	Name   string
	Paths  []string // the changed paths inside the area
	Owners []string // the area's owners, or the policy's default owners
}

// Touched returns the critical areas that any of paths falls in, in policy
// order (R-REV-11).
func (p Policy) Touched(paths []string) []TouchedArea {
	var out []TouchedArea
	for _, a := range p.CriticalAreas {
		hit := TouchedArea{Name: a.Name, Owners: a.Owners}
		if len(hit.Owners) == 0 {
			hit.Owners = p.DefaultOwners
		}
		for _, path := range paths {
			if a.contains(path) {
				hit.Paths = append(hit.Paths, path)
			}
		}
		if len(hit.Paths) > 0 {
			out = append(out, hit)
		}
	}
	return out
}

func (a CriticalArea) contains(path string) bool {
	for _, g := range a.Paths {
		if ok, _ := doublestar.Match(g, path); ok {
			return true
		}
	}
	return false
}
