package eval

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestSpecCoverage checks the spec and the tags on tests (E-HAR-01) and
// reports which rules have a code check so far. With MINT_EVAL_REPORT set
// to a file path, it appends the report there as Markdown; CI points it at
// the job summary.
func TestSpecCoverage(t *testing.T) {
	Rule(t, "E-HAR-01", "E-HAR-04")
	root := Root(t)
	spec, err := LoadSpec(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Requirements) < 100 || len(spec.Rules) < 100 {
		t.Fatalf("parsed only %d requirements and %d rules: has the table format changed?", len(spec.Requirements), len(spec.Rules))
	}

	tags, bad, err := ScanTags(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range spec.Problems(tags, bad) {
		t.Error(p)
	}
	checked := map[string][]Tag{}
	for _, tag := range tags {
		checked[tag.Rule] = append(checked[tag.Rule], tag)
	}
	report(t, spec, checked)
}

func report(t *testing.T, spec *Spec, checked map[string][]Tag) {
	var b strings.Builder
	n := 0
	for _, r := range spec.RuleList() {
		if len(checked[r.ID]) > 0 {
			n++
		}
	}
	fmt.Fprintf(&b, "## Eval rules: %d of %d have a code check\n\n", n, len(spec.Rules))
	fmt.Fprintf(&b, "Backends: %s. Judge rules run from M8.\n\n", strings.Join(BackendNames, ", "))
	fmt.Fprintln(&b, "| Rule | Type | Runs on | Checked by |")
	fmt.Fprintln(&b, "|------|------|---------|------------|")
	for _, r := range spec.RuleList() {
		var by []string
		seen := map[string]bool{}
		for _, tag := range checked[r.ID] {
			if !seen[tag.Test] {
				by = append(by, "`"+tag.Test+"`")
				seen[tag.Test] = true
			}
		}
		status := strings.Join(by, ", ")
		if status == "" {
			status = "pending"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", r.ID, r.Type, r.RunsOn, status)
	}
	t.Logf("%d of %d eval rules have a code check", n, len(spec.Rules))
	if path := os.Getenv("MINT_EVAL_REPORT"); path != "" {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		f.WriteString(b.String())
	}
}

// TestEvalsStayInMint checks that evals are not part of the mint binary
// and run in mint's CI on every pull request (E-HAR-06).
func TestEvalsStayInMint(t *testing.T) {
	Rule(t, "E-HAR-06")
	root := Root(t)
	out, err := exec.Command("go", "list", "-f", `{{.ImportPath}}: {{join .Imports " "}}`, "github.com/lasselundstenjensen/mint/...").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "/internal/eval") && !strings.HasPrefix(line, "github.com/lasselundstenjensen/mint/internal/eval") {
			t.Errorf("only tests may import the eval harness: %s", line)
		}
	}
	ci, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"pull_request:", "go test ./...", "name: Build and test"} {
		if !strings.Contains(string(ci), want) {
			t.Errorf("ci.yml must contain %q so evals run on every PR", want)
		}
	}
	if strings.Contains(string(ci), "MINT_MODEL_EVALS") {
		t.Error("ci.yml must not turn on the evals that call a real model (ADR 0013)")
	}
}

// TestProblemsAreFound runs the checks on a broken spec fixture.
func TestProblemsAreFound(t *testing.T) {
	Rule(t, "E-HAR-01", "E-HAR-04")
	spec, err := LoadSpec(filepath.Join("testdata", "badspec"))
	if err != nil {
		t.Fatal(err)
	}
	tags := []Tag{
		{Rule: "E-X-99", Func: "Rule", Test: "TestA", Position: "a_test.go:1"},
		{Rule: "E-LOC-01", Func: "Backends", Test: "TestB", Position: "b_test.go:1"},
	}
	got := strings.Join(spec.Problems(tags, []string{"c_test.go:3"}), "\n")
	for _, want := range []string{
		"E-ALL-01 cites R-GONE-01, which is not in requirements.md",
		"E-ALL-02 cites no requirement",
		"R-UNCOVERED-01 has Eval yes but no eval rule cites it",
		"R-NOREASON-01 has Eval no but is not listed",
		"c_test.go:3: eval rule IDs must be string literals",
		"TestA tags E-X-99, which is not in eval-rules.md",
		"E-LOC-01 runs on \"local\", so tag it with eval.Rule",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing problem %q in:\n%s", want, got)
		}
	}
}
