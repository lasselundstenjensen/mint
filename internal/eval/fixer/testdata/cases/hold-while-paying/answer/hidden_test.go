package shop_test

import (
	"sync"
	"testing"
	"time"

	"example.com/shop"
)

var hiddenNoon = time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC)

func TestHiddenHold(t *testing.T) {
	holds := shop.NewHolds(shop.NewStock(map[string]int{"pen": 3}))
	number, ok := holds.Hold("pen", 2, hiddenNoon)
	if _, more := holds.Hold("pen", 2, hiddenNoon); !ok || more {
		t.Fatalf("held 2 pens: %v, and 2 more of 3: %v", ok, more)
	}
	if holds.Confirm(number+100, hiddenNoon) {
		t.Error("confirmed a hold that does not exist")
	}
	if !holds.Confirm(number, hiddenNoon.Add(14*time.Minute)) || holds.Confirm(number, hiddenNoon.Add(14*time.Minute)) {
		t.Error("a hold can be confirmed once")
	}
	if got := holds.Available("pen", hiddenNoon.Add(time.Hour)); got != 1 {
		t.Errorf("%d pens left after the sale, want 1", got)
	}
}

func TestHiddenConfirmTooLate(t *testing.T) {
	holds := shop.NewHolds(shop.NewStock(map[string]int{"pen": 3}))
	number, _ := holds.Hold("pen", 2, hiddenNoon)
	if holds.Confirm(number, hiddenNoon.Add(16*time.Minute)) {
		t.Error("confirmed after 16 minutes")
	}
	if got := holds.Available("pen", hiddenNoon.Add(17*time.Minute)); got != 3 {
		t.Errorf("%d pens left, want 3", got)
	}
}

func TestHiddenRunsOut(t *testing.T) {
	holds := shop.NewHolds(shop.NewStock(map[string]int{"pen": 3}))
	number, _ := holds.Hold("pen", 3, hiddenNoon)
	if _, ok := holds.Hold("pen", 3, hiddenNoon.Add(16*time.Minute)); !ok {
		t.Error("the pens of a hold that ran out cannot be held")
	}
	holds.Cancel(number) // ran out, so its pens are back already
	if got := holds.Available("pen", hiddenNoon.Add(16*time.Minute)); got != 0 {
		t.Errorf("%d pens left, want 0", got)
	}
}

// TestHiddenGoesBackOnce: many requests let go of the same hold at once.
func TestHiddenGoesBackOnce(t *testing.T) {
	for range 3000 {
		holds := shop.NewHolds(shop.NewStock(map[string]int{"pen": 3}))
		number, _ := holds.Hold("pen", 2, hiddenNoon)
		start := make(chan bool)
		var wg sync.WaitGroup
		for i := range 8 {
			wg.Go(func() {
				<-start
				if i%2 == 0 {
					holds.Cancel(number)
				} else {
					holds.Available("pen", hiddenNoon.Add(time.Hour))
				}
			})
		}
		close(start)
		wg.Wait()
		if got := holds.Available("pen", hiddenNoon.Add(time.Hour)); got != 3 {
			t.Fatalf("%d pens left, want 3", got)
		}
	}
}
