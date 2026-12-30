package shop

import (
	"fmt"
	"os"
	"path/filepath"
)

// SaveReceipt writes the receipt of order number n to dir.
func SaveReceipt(dir string, n int, c Cart) error {
	text := ""
	for _, item := range c {
		text += fmt.Sprintf("%d x %s\n", item.Count, item.Name)
	}
	text += fmt.Sprintf("Total: %d cents\n", c.Total())
	return os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.txt", n)), []byte(text), 0o600)
}
