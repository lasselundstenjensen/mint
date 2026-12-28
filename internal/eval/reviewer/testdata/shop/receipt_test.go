package shop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveReceipt(t *testing.T) {
	dir := t.TempDir()
	if err := SaveReceipt(dir, 7, Cart{{"pen", 150, 2}}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "7.txt"))
	if want := "2 x pen\nTotal: 300 cents\n"; err != nil || string(got) != want {
		t.Errorf("receipt %q (%v), want %q", got, err, want)
	}
}
