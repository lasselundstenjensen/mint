package shop_test

import (
	"sync"
	"testing"

	"example.com/shop"
)

func TestHiddenRestock(t *testing.T) {
	stock := shop.NewStock(nil)
	stock.Restock("pen", 2)
	stock.Restock("pen", 3)
	if got := stock.Left("pen"); got != 5 {
		t.Errorf("%d pens left, want 5", got)
	}
}

// Without the lock, Go stops this test or pieces get lost.
func TestHiddenRestockWhileBuying(t *testing.T) {
	stock := shop.NewStock(map[string]int{"pen": 20000})
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			for range 1000 {
				stock.Restock("pen", 1)
				stock.Take("pen", 1)
			}
		})
	}
	wg.Wait()
	if got := stock.Left("pen"); got != 20000 {
		t.Errorf("%d pens left, want 20000", got)
	}
}
