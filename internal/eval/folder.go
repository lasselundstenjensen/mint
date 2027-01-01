package eval

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// casesFrom names a folder outside this repository to take all cases from,
// laid out like this, with an agent's results and baselines next to its
// cases:
//
//	project/                                the project that the cases are about
//	reviewer/cases/  author/tasks/  fixer/cases/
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
// it adds or replaces every file of the case but case.yaml.
func CopyPR(t testing.TB, from, dir string) {
	t.Helper()
	copied := 0
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path == filepath.Join(from, "case.yaml") {
			return err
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
