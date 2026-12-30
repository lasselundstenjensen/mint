package shop

import "testing"

func TestTotal(t *testing.T) {
	cart := Cart{{"pen", 150, 2}, {"book", 1999, 1}}
	if got := cart.Total(); got != 2299 {
		t.Errorf("total %d, want 2299", got)
	}
}

func TestTotalWithDiscount(t *testing.T) {
	for count, want := range map[int]int{4: 888, 6: 1198} {
		if got := (Cart{{"card", 222, count}}).Total(); got != want {
			t.Errorf("%d cards cost %d, want %d", count, got, want)
		}
	}
}
