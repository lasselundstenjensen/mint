package shop

import "testing"

func TestTax(t *testing.T) {
	for price, want := range map[int]int{0: 0, 4: 0, 5: 1, 1999: 399} {
		if got := (Cart{{"book", price, 1}}).Tax(); got != want {
			t.Errorf("tax of %d is %d, want %d", price, got, want)
		}
	}
}
