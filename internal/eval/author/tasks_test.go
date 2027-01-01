package author

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestMain sends the logs of every test run to mint.test.log (R-CLI-10).
func TestMain(m *testing.M) {
	os.Exit(eval.RunLogged(m, api.TestLogFile))
}

// shop is the project that all tasks are about, the one of the reviewer's
// evals too.
const shop = "../reviewer/testdata/shop"

// task is an issue and what a good author does with it: open a PR that
// changes only some files, or ask.
type task struct {
	Name  string `yaml:"-"` // of its folder
	Issue struct{ Title, Body string }
	Paths []string // files that the PR may change
	Asks  string   // question or adr, if a human must decide first
}

func loadTasks(t *testing.T) []task {
	t.Helper()
	files, err := filepath.Glob("testdata/tasks/*/task.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no tasks: %v", err)
	}
	var tasks []task
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		k := task{Name: filepath.Base(filepath.Dir(file))}
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		if err := dec.Decode(&k); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		tasks = append(tasks, k)
	}
	return tasks
}

// hidden runs the task's hidden tests on the project in dir, together with
// the project's own.
func (k task) hidden(t *testing.T, dir string) (passed bool, output string) {
	t.Helper()
	copyFile(t, filepath.Join("testdata/tasks", k.Name, "hidden_test.go"), filepath.Join(dir, "hidden_test.go"))
	cmd := exec.Command("go", "test", "./...")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return err == nil, string(out)
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err == nil {
		err = os.WriteFile(to, data, 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// TestTasks checks the tasks themselves, without a model: each can be
// solved within its paths, and its hidden tests notice if it is not.
//
//	shop                  ──► hidden tests fail
//	shop + solution.patch ──► hidden tests and the shop's own pass
func TestTasks(t *testing.T) {
	t.Parallel()
	for _, k := range loadTasks(t) {
		t.Run(k.Name, func(t *testing.T) {
			t.Parallel()
			if k.Asks != "" {
				if k.Asks != "question" && k.Asks != "adr" || len(k.Paths) > 0 {
					t.Errorf("asks %q with paths %q: want question or adr, and no paths", k.Asks, k.Paths)
				}
				return
			}
			dir := t.TempDir()
			if err := os.CopyFS(dir, os.DirFS(shop)); err != nil {
				t.Fatal(err)
			}
			if passed, _ := k.hidden(t, dir); passed {
				t.Error("the hidden tests pass before the issue is solved")
			}
			patch, err := filepath.Abs(filepath.Join("testdata/tasks", k.Name, "solution.patch"))
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range strings.Split(eval.Git(t, dir, "apply", "--numstat", patch), "\n") {
				if file := line[strings.LastIndex(line, "\t")+1:]; !slices.Contains(k.Paths, file) {
					t.Errorf("the solution changes %s, which is not in paths", file)
				}
			}
			eval.Git(t, dir, "apply", patch)
			if passed, output := k.hidden(t, dir); !passed {
				t.Errorf("the solution fails:\n%s", output)
			}
		})
	}
}
