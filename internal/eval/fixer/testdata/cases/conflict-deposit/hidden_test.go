package shop

import "testing"

func TestHidden(t *testing.T) {
	for count, want := range map[int]int{4: 540, 5: 615} {
		if got := (Cart{{Name: "cola", Price: 120, Count: count, Deposit: 15}}).Total(); got != want {
			t.Errorf("%d colas cost %d, want %d", count, got, want)
		}
	}
}
