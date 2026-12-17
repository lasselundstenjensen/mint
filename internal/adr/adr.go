// Package adr checks architecture decision records (R-ADR-02, R-ADR-03,
// R-ADR-08). mint runs the same check on its own docs/adr in CI and, from
// M5, on a managed project's ADRs when a PR lands.
package adr

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	fileRE   = regexp.MustCompile(`^([0-9]{4})-[a-z0-9]+(-[a-z0-9]+)*\.md$`)
	titleRE  = regexp.MustCompile(`^# ([0-9]+)\. \S`)
	statusRE = regexp.MustCompile(`^(?i:proposed|accepted|deprecated|superseded by ADR-[0-9]{4})$`)
	imageRE  = regexp.MustCompile(`!\[[^\]]*\]\(|<img\b|\.(png|jpe?g|gif|svg|webp)\b`)
	sections = []string{"Status", "Context", "Decision", "Consequences"}
)

// Lint returns every problem with the ADRs in dir, or nil. Files that are
// not Markdown (such as a README) are ignored, except images, which are
// not allowed: diagrams are Mermaid blocks (R-ADR-08).
func Lint(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var problems []string
	add := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }
	var numbers []int
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			add("%s: no directories in the ADR folder", name)
			continue
		}
		if imageRE.MatchString(name) {
			add("%s: images are not allowed; draw diagrams as Mermaid blocks", name)
			continue
		}
		if !strings.HasSuffix(name, ".md") || strings.EqualFold(name, "README.md") {
			continue
		}
		m := fileRE.FindStringSubmatch(name)
		if m == nil {
			add("%s: name must be NNNN-kebab-title.md", name)
			continue
		}
		n, _ := strconv.Atoi(m[1])
		numbers = append(numbers, n)
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		for _, p := range lintOne(n, string(data)) {
			add("%s: %s", name, p)
		}
	}
	sort.Ints(numbers)
	for i, n := range numbers {
		if n != i+1 {
			add("ADR numbers must run 1, 2, 3 ... with no gaps or reuse: found %v", numbers)
			break
		}
	}
	return problems, nil
}

func lintOne(n int, text string) []string {
	var problems []string
	lines := strings.Split(text, "\n")
	if m := titleRE.FindStringSubmatch(lines[0]); m == nil {
		problems = append(problems, `first line must be the title "# N. Title"`)
	} else if t, _ := strconv.Atoi(m[1]); t != n {
		problems = append(problems, fmt.Sprintf("title number %d does not match file number %d", t, n))
	}
	if imageRE.MatchString(text) {
		problems = append(problems, "images are not allowed; draw diagrams as Mermaid blocks")
	}
	// Sections in order, outside code blocks.
	var found []string
	status := ""
	inCode := false
	for i, l := range lines {
		if strings.HasPrefix(l, "```") {
			inCode = !inCode
			continue
		}
		if inCode || !strings.HasPrefix(l, "## ") {
			continue
		}
		h := strings.TrimSpace(strings.TrimPrefix(l, "## "))
		found = append(found, h)
		if h == "Status" {
			for _, s := range lines[i+1:] {
				if s = strings.TrimSpace(s); s != "" {
					status = s
					break
				}
			}
		}
	}
	if strings.Join(found, ",") != strings.Join(sections, ",") {
		problems = append(problems, fmt.Sprintf("sections must be exactly %s, in order; found %s",
			strings.Join(sections, ", "), strings.Join(found, ", ")))
	}
	if !statusRE.MatchString(status) {
		problems = append(problems, fmt.Sprintf("status %q must be Proposed, Accepted, Deprecated or Superseded by ADR-NNNN", status))
	}
	return problems
}
