package adr

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestMintADRs lints mint's own docs/adr (E-ADR-01).
func TestMintADRs(t *testing.T) {
	eval.Rule(t, "E-ADR-01")
	problems, err := Lint(filepath.Join(eval.Root(t), "docs", "adr"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		t.Error(p)
	}
}

const good = "# %d. Do a thing\n\nDate: 2026-12-14\n\n## Status\n\n%s\n\n## Context\n\nx\n\n## Decision\n\n```mermaid\nflowchart LR\n  a --> b\n```\n\n## Consequences\n\nx\n"

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestLintFindsProblems seeds every kind of broken ADR (E-ADR-01).
func TestLintFindsProblems(t *testing.T) {
	eval.Rule(t, "E-ADR-01")
	dir := t.TempDir()
	write(t, dir, "0001-ok.md", fmt.Sprintf(good, 1, "Accepted"))
	write(t, dir, "0002-superseded.md", fmt.Sprintf(good, 2, "Superseded by ADR-0001"))
	if p, err := Lint(dir); err != nil || len(p) != 0 {
		t.Fatalf("valid ADRs: %v %v", p, err)
	}
	cases := map[string]struct{ name, body, want string }{
		"bad name":     {"0003_Bad.md", fmt.Sprintf(good, 3, "Accepted"), "name must be"},
		"title number": {"0003-x.md", fmt.Sprintf(good, 4, "Accepted"), "title number 4"},
		"bad status":   {"0003-x.md", fmt.Sprintf(good, 3, "Approved"), `status "Approved"`},
		"no decision":  {"0003-x.md", strings.Replace(fmt.Sprintf(good, 3, "Accepted"), "## Decision", "## Choice", 1), "sections must be"},
		"image link":   {"0003-x.md", fmt.Sprintf(good, 3, "Accepted") + "![d](d.png)\n", "images are not allowed"},
		"image file":   {"diagram.png", "", "images are not allowed"},
		"gap":          {"0004-x.md", fmt.Sprintf(good, 4, "Accepted"), "no gaps"},
	}
	for name, c := range cases {
		d := t.TempDir()
		write(t, d, "0001-ok.md", fmt.Sprintf(good, 1, "Accepted"))
		write(t, d, "0002-ok.md", fmt.Sprintf(good, 2, "Proposed"))
		write(t, d, c.name, c.body)
		p, err := Lint(d)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(p, "\n"), c.want) {
			t.Errorf("%s: want a problem containing %q, got %v", name, c.want, p)
		}
	}
}
