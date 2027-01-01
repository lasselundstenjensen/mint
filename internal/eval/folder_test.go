package eval

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestCasesFromOutside: all three evals take their cases, and the project
// they are about, from another folder, and check them there. The project can
// have several packages.
//
//	project/stock/stock.go   ◄── reviewer/cases/remove (a PR that changes it)
//	                                      ▲
//	author/tasks/ask                      └── fixer/cases/wrong (a wrong comment on it)
func TestCasesFromOutside(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for name, text := range map[string]string{
		"project/go.mod":                           "module example.com/depot\n\ngo 1.24\n",
		"project/stock/stock.go":                   "package stock\n\nvar Left = 1\n",
		"reviewer/cases/remove/stock/stock.go":     "package stock\n\nvar Left = 0\n",
		"reviewer/cases/remove/case.yaml":          "issue: {title: Empty the stock, body: Now.}\npr: {title: 'feat: empty the stock', description: Done.}\n",
		"reviewer/cases/remove/answer/answer.yaml": "verdict: request-changes\ndefects: [{path: stock/stock.go, line: var Left = 0, what: It is a test.}]\n",
		"author/tasks/ask/task.yaml":               "issue: {title: Sell something, body: Or not.}\n",
		"author/tasks/ask/answer/answer.yaml":      "asks: question\n",
		"fixer/cases/wrong/case.yaml":              "pr: remove\ncomments: [{path: stock/stock.go, line: var Left = 0, body: Make it 1.}]\n",
		"fixer/cases/wrong/answer/answer.yaml":     "{}\n",
		"fixer/cases/wrong/answer/hidden_test.go": "package depot_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/depot/stock\"\n)\n\n" +
			"func TestLeft(t *testing.T) {\n\tif stock.Left != 0 {\n\t\tt.Error(stock.Left)\n\t}\n}\n",
	} {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "test", "-v", "-run", "^(TestCases|TestTasks)$", "./reviewer", "./author", "./fixer")
	cmd.Env = append(os.Environ(), casesFrom+"="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, name := range []string{"TestCases/remove", "TestTasks/ask", "TestCases/wrong"} {
		if !strings.Contains(string(out), "--- PASS: "+name+" ") {
			t.Errorf("%s did not run:\n%s", name, out)
		}
	}
}
