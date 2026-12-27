// Package internal_test checks the layering rules (R-ARCH-02, R-ARCH-03;
// eval rules E-ARCH-01 and E-ARCH-02).
package internal_test

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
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
	eval.Rule(t, "E-ARCH-01", "E-ARCH-02", "E-UI-03")
	front := []string{"internal/api", "internal/server", "cmd/"}
	rules := map[string][]string{
		// The core depends on nothing else in mint.
		"internal/core": {"internal/backend", "internal/api", "internal/config", "internal/workspace", "internal/git", "cmd/"},
		// Backends see the core's interfaces, never config or front-ends.
		"internal/backend/local": append([]string{"internal/config", "internal/workspace"}, front...),
		"internal/config":        append([]string{"internal/core", "internal/backend", "internal/workspace", "internal/git"}, front...),
		"internal/workspace":     append([]string{"internal/core", "internal/backend"}, front...),
		"internal/adr":           append([]string{"internal/backend", "internal/workspace"}, front...),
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
	// The front-ends, the CLI and the server (API and UI), may only
	// import the service API, and the CLI the server it starts; only
	// direct imports matter.
	for pkg, allowed := range map[string][]string{
		"internal/server": {mod + "internal/api"},
		"cmd/mint":        {mod + "internal/api", mod + "internal/server"},
	} {
		out, err := exec.Command("go", "list", "-f", `{{join .Imports "\n"}}`, mod+pkg).Output()
		if err != nil {
			t.Fatal(err)
		}
		for _, dep := range strings.Fields(string(out)) {
			if strings.HasPrefix(dep, mod) && !slices.Contains(allowed, dep) {
				t.Errorf("%s may only import %v, not %s", pkg, allowed, dep)
			}
		}
	}
}
