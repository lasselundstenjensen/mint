// Package internal_test checks the layering rules (R-ARCH-02, R-ARCH-03;
// eval rules E-ARCH-01 and E-ARCH-02).
package internal_test

import (
	"os/exec"
	"strings"
	"testing"
)

const mod = "github.com/lasselundstenjensen/mint/"

func imports(t *testing.T, pkg string) []string {
	t.Helper()
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", mod+pkg).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(out))
}

func TestLayering(t *testing.T) {
	rules := map[string][]string{
		"internal/core":          {"internal/backend", "internal/api", "cmd/"},
		"internal/backend/local": {"internal/api", "cmd/"},
		"cmd/mint":               {}, // checked below: only direct imports matter
	}
	for pkg, banned := range rules {
		for _, dep := range imports(t, pkg) {
			for _, b := range banned {
				if strings.HasPrefix(dep, mod+b) {
					t.Errorf("%s must not depend on %s", pkg, dep)
				}
			}
		}
	}
	out, err := exec.Command("go", "list", "-f", `{{join .Imports "\n"}}`, mod+"cmd/mint").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, dep := range strings.Fields(string(out)) {
		if strings.HasPrefix(dep, mod) && dep != mod+"internal/api" {
			t.Errorf("the CLI may only import the service API, not %s", dep)
		}
	}
}
