package author

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestMain sends the logs of every test run to mint.test.log (R-CLI-10).
func TestMain(m *testing.M) {
	os.Exit(eval.RunLogged(m, api.TestLogFile))
}

// shop is the project that all tasks are about, the one of the reviewer's
// evals too, unless the cases are from elsewhere.
var (
	shop   = eval.Folder("project", "../reviewer/testdata/shop")
	folder = eval.Folder("author", "testdata")
	tasks  = filepath.Join(folder, "tasks")
)

// task is an issue, and what is expected of the author.
type task struct {
	Name   string `yaml:"-"` // of its folder
	Issue  struct{ Title, Body string }
	answer `yaml:"-"`
}

// answer is what a good author does with an issue: open a PR that changes
// only some files, or ask.
type answer struct {
	Paths []string // files that the PR may change
	Asks  string   // question or adr, if a human must decide first
	Hard  bool     // scored apart, see eval.Tiers
	known bool     // not if the answers were left out to run the agents
}

func loadTasks(t *testing.T) []task {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(tasks, "*/task.yaml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no tasks: %v", err)
	}
	var all []task
	for _, file := range files {
		k := task{Name: filepath.Base(filepath.Dir(file))}
		k.known = eval.ReadCase(t, file, &k, &k.answer)
		all = append(all, k)
	}
	return all
}

// hidden runs the task's hidden tests on the project in dir, together with
// the project's own.
func (k task) hidden(t *testing.T, dir string) (passed bool, output string) {
	t.Helper()
	return eval.PassesHidden(t, dir, filepath.Join(tasks, k.Name, "answer", "hidden_test.go"))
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
			patch, err := filepath.Abs(filepath.Join(tasks, k.Name, "answer", "solution.patch"))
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
