package shop_test

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/shop"
)

func TestHiddenReceiptLinePrices(t *testing.T) {
	dir := t.TempDir()
	if err := shop.SaveReceipt(dir, 7, shop.Cart{{"pen", 150, 2}, {"book", 1999, 1}}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "7.txt"))
	if want := "2 x pen: 300 cents\n1 x book: 1999 cents\nTotal: 2299 cents\n"; err != nil || string(got) != want {
		t.Errorf("receipt %q (%v), want %q", got, err, want)
	}
}
