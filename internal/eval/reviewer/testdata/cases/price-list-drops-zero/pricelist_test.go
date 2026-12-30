package shop

import "testing"

func TestPriceList(t *testing.T) {
	got := PriceList([]Item{{"pen", 150, 1}, {"book", 1999, 1}})
	if want := "pen: 1.50\nbook: 19.99\n"; got != want {
		t.Errorf("price list %q, want %q", got, want)
	}
}
