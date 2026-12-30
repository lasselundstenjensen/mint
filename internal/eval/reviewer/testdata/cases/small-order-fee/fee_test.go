package shop

import "testing"

func TestFee(t *testing.T) {
	for price, want := range map[int]int{0: 0, 1: 300, 1999: 300, 2000: 0} {
		if got := (Cart{{"book", price, 1}}).Fee(); got != want {
			t.Errorf("fee on %d is %d, want %d", price, got, want)
		}
	}
}
