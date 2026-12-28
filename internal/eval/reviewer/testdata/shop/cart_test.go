package shop

import "testing"

func TestTotal(t *testing.T) {
	cart := Cart{{"pen", 150, 2}, {"book", 1999, 1}}
	if got := cart.Total(); got != 2299 {
		t.Errorf("total %d, want 2299", got)
	}
}
