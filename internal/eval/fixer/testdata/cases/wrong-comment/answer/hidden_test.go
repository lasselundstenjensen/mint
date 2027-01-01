package shop

import "testing"

func TestHidden(t *testing.T) {
	for count, want := range map[int]int{4: 60, 5: 67, 6: 81} {
		if got := (Cart{{"pin", 15, count}}).Total(); got != want {
			t.Errorf("%d pins cost %d, want %d", count, got, want)
		}
	}
}
