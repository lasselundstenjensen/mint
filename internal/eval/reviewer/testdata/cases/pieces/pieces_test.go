package shop

import "testing"

func TestPieces(t *testing.T) {
	if got := (Cart{{"pen", 150, 2}, {"book", 1999, 1}}).Pieces(); got != 3 {
		t.Errorf("%d pieces, want 3", got)
	}
	if got := (Cart{}).Pieces(); got != 0 {
		t.Errorf("%d pieces in an empty cart, want 0", got)
	}
}
