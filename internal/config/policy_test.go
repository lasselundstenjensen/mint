package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestDefaultCriticalAreas: the default policy marks mint's own config and
// CI workflows as critical, with no default owners and a 0.7 confidence
// threshold (R-REV-11, R-POL-04).
func TestDefaultCriticalAreas(t *testing.T) {
	eval.Rule(t, "E-POL-02")
	s, err := Parse(Defaults())
	if err != nil {
		t.Fatal(err)
	}
	p := s.Policy
	var globs []string
	for _, a := range p.CriticalAreas {
		globs = append(globs, a.Paths...)
	}
	if strings.Join(globs, " ") != ".mint/** .github/workflows/**" {
		t.Errorf("critical areas: %v", globs)
	}
	if len(p.DefaultOwners) != 0 || p.ConfidenceThreshold != 0.7 {
		t.Errorf("default owners %v, threshold %v", p.DefaultOwners, p.ConfidenceThreshold)
	}
	if def, _ := ParsePolicy(nil); def.ConfidenceThreshold != 0.7 || len(def.CriticalAreas) != 2 {
		t.Errorf("no policy file: %+v", def)
	}
}

func TestInvalidCriticalAreasAreRejected(t *testing.T) {
	eval.Rule(t, "E-MODE-03")
	area := func(body string) string { return "critical_areas:\n  - name: auth\n" + body }
	cases := map[string]struct{ policy, want string }{
		"no name":        {"critical_areas:\n  - paths: [auth/**]\n", "a critical area has no name"},
		"no paths":       {area(""), `critical area "auth" has no paths`},
		"bad glob":       {area("    paths: [\"auth/[\"]\n"), `critical area "auth": bad path pattern "auth/["`},
		"owner no email": {area("    paths: [auth/**]\n    owners: [bob]\n"), `owner "bob" is not an email address`},
		"default owner":  {"default_owners: [bob]\n", `owner "bob" is not an email address`},
		"threshold high": {"confidence_threshold: 1.5\n", "confidence_threshold is 1.5: use a number from 0 to 1"},
	}
	for name, c := range cases {
		_, err := ParsePolicy([]byte(c.policy))
		if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want config error containing %q", name, err, c.want)
		}
	}
}

// readFixture reads the files of an older layout from testdata.
func readFixture(t *testing.T, layout string) Files {
	t.Helper()
	f := Files{}
	for _, n := range []string{ConfigFile, PolicyFile, LabelsFile} {
		data, err := os.ReadFile(filepath.Join("testdata", layout, n))
		if err != nil {
			t.Fatal(err)
		}
		f[n] = data
	}
	return f
}

// TestMigrateLayout1: layout 1 files, with the user's own edits, become
// valid layout 2 files that keep those edits and gain the default critical
// areas (R-NF-06).
func TestMigrateLayout1(t *testing.T) {
	eval.Rule(t, "E-NF-02")
	f := readFixture(t, "layout1")
	f[PolicyFile] = []byte(strings.Replace(string(f[PolicyFile]), "required_approvals: 1", "required_approvals: 2", 1))
	plan, err := DefaultMigrator().Plan(1)
	if err != nil || len(plan) != Layout-1 {
		t.Fatalf("plan from layout 1: %v %v", plan, err)
	}
	next := f.Clone()
	for _, step := range plan {
		if next, err = step.Apply(next); err != nil {
			t.Fatal(err)
		}
	}
	s, err := Parse(next)
	if err != nil {
		t.Fatalf("migrated files do not parse: %v\n%s", err, next[PolicyFile])
	}
	if s.Config.Layout != Layout || s.Policy.RequiredApprovals != 2 || len(s.Policy.CriticalAreas) != 2 || s.Policy.PreLandChecks == nil {
		t.Errorf("migrated: layout %d, policy %+v", s.Config.Layout, s.Policy)
	}
	if string(next[LabelsFile]) != string(f[LabelsFile]) {
		t.Error("labels.yaml changed")
	}
	if string(next[AgentsFile]) != string(defaultAgents) || string(next["reviewer.md"]) != string(defaultReviewer) ||
		string(next["author.md"]) != string(defaultAuthor) || string(next["fixer.md"]) != string(defaultFixer) {
		t.Error("the default agents were not added")
	}
}

// TestTouchedAreas: a change touches an area when any of its paths matches
// one of the area's globs; owners fall back to default_owners (R-REV-11).
func TestTouchedAreas(t *testing.T) {
	eval.Rule(t, "E-REV-05")
	p := Policy{
		CriticalAreas: []CriticalArea{
			{Name: "auth", Paths: []string{"internal/auth/**"}, Owners: []string{"sec@example.com"}},
			{Name: "CI", Paths: []string{".github/workflows/**", "Makefile"}},
		},
		DefaultOwners: []string{"lead@example.com"},
	}
	got := p.Touched([]string{"README.md", "internal/auth/token/jwt.go", "Makefile", "internal/auth/login.go"})
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	if got[0].Name != "auth" || strings.Join(got[0].Paths, " ") != "internal/auth/token/jwt.go internal/auth/login.go" ||
		strings.Join(got[0].Owners, " ") != "sec@example.com" {
		t.Errorf("auth: %+v", got[0])
	}
	if got[1].Name != "CI" || strings.Join(got[1].Owners, " ") != "lead@example.com" {
		t.Errorf("CI: %+v", got[1])
	}
	if len(p.Touched([]string{"README.md", "internal/authx.go"})) != 0 {
		t.Error("paths outside every area must touch none")
	}
}

// TestDefaultPolicyMatchesMigration: a repository migrated to the current
// layout gets the same policy text as one set up fresh: the defaults end
// with what each migration step appends, in order.
func TestDefaultPolicyMatchesMigration(t *testing.T) {
	eval.Rule(t, "E-NF-02")
	if !strings.HasSuffix(string(Defaults()[PolicyFile]), string(layout2Policy)+string(layout3Policy)) {
		t.Error("defaults/policy.yaml must end with migrations/layout2-policy.yaml then layout3-policy.yaml")
	}
}

// TestPreLandChecks: pre-land checks are named shell commands; names are
// unique and both fields are required (R-MRG-10).
//
//	pre_land_checks:                       result
//	- {name: test, run: go test ./...}     ok
//	- {name: "", run: x}                   no name
//	- {name: test, run: ""}                no command
//	- test twice                           duplicate name
func TestPreLandChecks(t *testing.T) {
	eval.Rule(t, "E-MRG-09")
	p, err := ParsePolicy([]byte("pre_land_checks:\n  - name: test\n    run: go test ./...\n"))
	if err != nil || len(p.PreLandChecks) != 1 || p.PreLandChecks[0] != (PreLandCheck{Name: "test", Run: "go test ./..."}) {
		t.Fatalf("%+v %v", p.PreLandChecks, err)
	}
	if d := DefaultPolicy(); d.PreLandChecks == nil || len(d.PreLandChecks) != 0 {
		t.Errorf("default pre-land checks: %#v, want none", d.PreLandChecks)
	}
	for name, yaml := range map[string]string{
		"no name":        "pre_land_checks:\n  - run: x\n",
		"no command":     "pre_land_checks:\n  - name: test\n",
		"duplicate name": "pre_land_checks:\n  - {name: test, run: a}\n  - {name: test, run: b}\n",
	} {
		if _, err := ParsePolicy([]byte(yaml)); !errors.Is(err, ErrConfig) {
			t.Errorf("%s: %v, want invalid", name, err)
		}
	}
}
