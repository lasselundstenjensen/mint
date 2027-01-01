package eval

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestPatch: a patch makes the same changes elsewhere, whatever they are.
//
//	one repository                            another, as it was before
//	text with blank ends, moved, binary ──► patch ──► the same files
func TestPatch(t *testing.T) {
	t.Parallel()
	before := map[string]string{"a.txt": "a\n\n \n", "old name.txt": "moved\n"}
	after := map[string]string{"a.txt": "b\n\n \n", "new name.txt": "moved\n", "x.bin": "\x00\x01"}
	repo := func() string {
		dir := Repo(t, "Alice")
		writeFiles(t, dir, before)
		Git(t, dir, "add", "-A")
		Git(t, dir, "commit", "-qm", "feat: start")
		return dir
	}
	one, other := repo(), repo()
	Git(t, one, "rm", "-q", "old name.txt")
	writeFiles(t, one, after)
	Git(t, one, "add", "-A")
	Git(t, one, "commit", "-qm", "feat: change")

	files := Apply(t, other, Patch(t, one, "main~1..main"))
	slices.Sort(files)
	if want := []string{"a.txt", "new name.txt", "old name.txt", "x.bin"}; !slices.Equal(files, want) {
		t.Errorf("changed %q, want %q", files, want)
	}
	for name, want := range after {
		if got, _ := os.ReadFile(filepath.Join(other, name)); string(got) != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	if Apply(t, other, "") != nil {
		t.Error("an empty patch changes files")
	}
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
