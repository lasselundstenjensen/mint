package eval

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"go.yaml.in/yaml/v3"
)

// casesFrom names a folder outside this repository to take all cases from,
// laid out like this, with an agent's results and baselines next to its
// cases:
//
//	project/                                the project that the cases are about
//	reviewer/cases/  author/tasks/  fixer/cases/
//
// What is expected of an agent is in the folder answer of each case. Running
// the agents does not need it, only scoring does.
const casesFrom = "MINT_EVAL_CASES"

// Folder is where part of the cases is: practice, in this repository, unless
// casesFrom is set.
func Folder(part, practice string) string {
	if dir := os.Getenv(casesFrom); dir != "" {
		return filepath.Join(dir, part)
	}
	return practice
}

// CopyPR makes the changes of a reviewer case's PR to the project in dir:
// it adds or replaces every file of the case but case.yaml and the answer.
func CopyPR(t testing.TB, from, dir string) {
	t.Helper()
	copied := 0
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case path == filepath.Join(from, "answer"):
			return fs.SkipDir
		case d.IsDir() || path == filepath.Join(from, "case.yaml"):
			return nil
		}
		name, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		copied++
		to := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		return os.WriteFile(to, data, 0o644)
	})
	if err != nil || copied == 0 {
		t.Fatalf("no PR in %s: %v", from, err)
	}
}

// ReadCase reads the YAML file about a case, and what is expected for it if
// that is there. It refuses keys that it does not know.
func ReadCase(t testing.TB, file string, about, answer any) (known bool) {
	t.Helper()
	readYAML(t, file, about)
	file = filepath.Join(filepath.Dir(file), "answer", "answer.yaml")
	if _, err := os.Stat(file); errors.Is(err, fs.ErrNotExist) {
		return false
	}
	readYAML(t, file, answer)
	return true
}

func readYAML(t testing.TB, file string, into any) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(into); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
}
