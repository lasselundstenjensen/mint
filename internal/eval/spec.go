package eval

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Requirement is one row of docs/spec/requirements.md.
type Requirement struct {
	ID   string
	Eval bool // the Eval column says yes
}

// EvalRule is one row of docs/spec/eval-rules.md.
type EvalRule struct {
	ID      string
	Reqs    []string
	Type    string // code, judge or both
	RunsOn  string // all, local, static or config for system rules; empty for agent rules
	Section string
}

// Spec is the parsed spec.
type Spec struct {
	Requirements map[string]Requirement
	Rules        map[string]EvalRule
	NotEvaluated map[string]bool // requirements listed under "Requirements not evaluated"
}

var (
	reqIDRE  = regexp.MustCompile(`R-[A-Z]+-[0-9]{2}`)
	ruleIDRE = regexp.MustCompile(`E-[A-Z]+-[0-9]{2}`)
)

// LoadSpec parses requirements.md and eval-rules.md in root/docs/spec.
func LoadSpec(root string) (*Spec, error) {
	s := &Spec{Requirements: map[string]Requirement{}, Rules: map[string]EvalRule{}, NotEvaluated: map[string]bool{}}
	dir := filepath.Join(root, "docs", "spec")
	reqs, err := os.ReadFile(filepath.Join(dir, "requirements.md"))
	if err != nil {
		return nil, err
	}
	for _, cells := range tableRows(string(reqs)) {
		if len(cells) != 3 || !reqIDRE.MatchString(cells[0]) || cells[0] != reqIDRE.FindString(cells[0]) {
			continue
		}
		if _, dup := s.Requirements[cells[0]]; dup {
			return nil, fmt.Errorf("requirements.md: %s is listed twice", cells[0])
		}
		switch cells[2] {
		case "yes", "no":
		default:
			return nil, fmt.Errorf("requirements.md: %s has Eval %q, want yes or no", cells[0], cells[2])
		}
		s.Requirements[cells[0]] = Requirement{ID: cells[0], Eval: cells[2] == "yes"}
	}

	rules, err := os.ReadFile(filepath.Join(dir, "eval-rules.md"))
	if err != nil {
		return nil, err
	}
	section := ""
	for _, line := range strings.Split(string(rules), "\n") {
		if strings.HasPrefix(line, "## ") {
			section = strings.TrimPrefix(line, "## ")
			continue
		}
		cells := rowCells(line)
		if section == "Requirements not evaluated" && len(cells) == 2 {
			for _, id := range reqIDRE.FindAllString(cells[0], -1) {
				s.NotEvaluated[id] = true
			}
			continue
		}
		// Rule rows have four cells: ID, rule, requirements, runs-on or type.
		if len(cells) != 4 || !ruleIDRE.MatchString(cells[0]) || cells[0] != ruleIDRE.FindString(cells[0]) {
			continue
		}
		r := EvalRule{ID: cells[0], Reqs: reqIDRE.FindAllString(cells[2], -1), Section: section}
		last := strings.ToLower(strings.Trim(cells[3], "* "))
		switch {
		case last == "all" || last == "local" || last == "static" || last == "config":
			// System rules are code checks unless the rule says **both**.
			r.RunsOn, r.Type = last, "code"
			if strings.Contains(cells[1], "**both**") {
				r.Type = "both"
			}
		case strings.HasPrefix(last, "code"):
			r.Type = "code"
		case strings.HasPrefix(last, "judge"):
			r.Type = "judge"
		case strings.HasPrefix(last, "both"):
			r.Type = "both"
		default:
			return nil, fmt.Errorf("eval-rules.md: %s has no type or runs-on value (got %q)", r.ID, cells[3])
		}
		if _, dup := s.Rules[r.ID]; dup {
			return nil, fmt.Errorf("eval-rules.md: %s is listed twice", r.ID)
		}
		s.Rules[r.ID] = r
	}
	return s, nil
}

func tableRows(md string) [][]string {
	var rows [][]string
	for _, line := range strings.Split(md, "\n") {
		if c := rowCells(line); c != nil {
			rows = append(rows, c)
		}
	}
	return rows
}

// rowCells splits a Markdown table row into trimmed cells.
func rowCells(line string) []string {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "|") || !strings.HasSuffix(line, "|") || strings.HasPrefix(line, "|--") || strings.HasPrefix(line, "|---") {
		return nil
	}
	parts := strings.Split(strings.Trim(line, "|"), "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// Tag is one call of Rule or Backends found in a test file.
type Tag struct {
	Rule     string
	Func     string // Rule or Backends
	Test     string // enclosing function
	Position string // file:line, relative to the repository root
}

// ScanTags finds every eval.Rule and eval.Backends call in the *_test.go
// files under root, and the arguments that are not string literals.
func ScanTags(root string) ([]Tag, []string, error) {
	var tags []Tag
	var bad []string
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); path != root && (strings.HasPrefix(n, ".") || n == "testdata" || n == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				name := calledName(call, f.Name.Name)
				if name == "" {
					return true
				}
				for _, arg := range call.Args[1:] {
					pos := fmt.Sprintf("%s:%d", rel, fset.Position(arg.Pos()).Line)
					lit, ok := arg.(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						bad = append(bad, pos)
						continue
					}
					id, _ := strconv.Unquote(lit.Value)
					tags = append(tags, Tag{Rule: id, Func: name, Test: fn.Name.Name, Position: pos})
				}
				return true
			})
		}
		return nil
	})
	sort.Slice(tags, func(i, j int) bool { return tags[i].Rule+tags[i].Position < tags[j].Rule+tags[j].Position })
	return tags, bad, err
}

// calledName returns Rule or Backends when call is eval.Rule(...) or
// eval.Backends(...), or a bare Rule(...) inside package eval itself.
func calledName(call *ast.CallExpr, pkg string) string {
	var name string
	switch fun := call.Fun.(type) {
	case *ast.SelectorExpr:
		if x, ok := fun.X.(*ast.Ident); !ok || x.Name != "eval" {
			return ""
		}
		name = fun.Sel.Name
	case *ast.Ident:
		if pkg != "eval" && pkg != "eval_test" {
			return ""
		}
		name = fun.Name
	default:
		return ""
	}
	if (name != "Rule" && name != "Backends") || len(call.Args) < 2 {
		return ""
	}
	return name
}

// RuleList returns the rules sorted by ID.
func (s *Spec) RuleList() []EvalRule {
	var out []EvalRule
	for _, r := range s.Rules {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Problems lists every way the spec and the test tags break E-HAR-01 and
// E-HAR-04. bad holds positions of tags that are not string literals.
func (s *Spec) Problems(tags []Tag, bad []string) []string {
	var out []string
	cited := map[string]bool{}
	for _, r := range s.RuleList() {
		if len(r.Reqs) == 0 {
			out = append(out, fmt.Sprintf("%s cites no requirement", r.ID))
		}
		for _, req := range r.Reqs {
			if _, ok := s.Requirements[req]; !ok {
				out = append(out, fmt.Sprintf("%s cites %s, which is not in requirements.md", r.ID, req))
			}
			cited[req] = true
		}
	}
	var ids []string
	for id := range s.Requirements {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		switch req := s.Requirements[id]; {
		case req.Eval && !cited[id]:
			out = append(out, fmt.Sprintf("%s has Eval yes but no eval rule cites it", id))
		case !req.Eval && !s.NotEvaluated[id]:
			out = append(out, fmt.Sprintf("%s has Eval no but is not listed under \"Requirements not evaluated\" with a reason", id))
		}
	}
	for id := range s.NotEvaluated {
		if req, ok := s.Requirements[id]; !ok || req.Eval {
			out = append(out, fmt.Sprintf("%s is listed as not evaluated but has Eval yes or does not exist", id))
		}
	}
	for _, pos := range bad {
		out = append(out, pos+": eval rule IDs must be string literals")
	}
	for _, tag := range tags {
		r, ok := s.Rules[tag.Rule]
		switch {
		case !ok:
			out = append(out, fmt.Sprintf("%s: %s tags %s, which is not in eval-rules.md", tag.Position, tag.Test, tag.Rule))
		case tag.Func == "Backends" && r.RunsOn != "all":
			out = append(out, fmt.Sprintf("%s: %s runs on %q, so tag it with eval.Rule, not eval.Backends", tag.Position, tag.Rule, r.RunsOn))
		case tag.Func == "Rule" && r.RunsOn == "all" && len(BackendNames) > 1:
			out = append(out, fmt.Sprintf("%s: %s runs on all backends: tag it with eval.Backends and run it per backend", tag.Position, tag.Rule))
		}
	}
	return out
}
