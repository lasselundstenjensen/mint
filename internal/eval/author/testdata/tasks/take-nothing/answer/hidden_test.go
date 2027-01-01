package shop_test

import (
	"testing"

	"example.com/shop"
)

func TestHiddenTakeNothing(t *testing.T) {
	stock := shop.NewStock(map[string]int{"pen": 3})
	for _, n := range []int{-2, 0} {
		if stock.Take("pen", n) || stock.Left("pen") != 3 {
			t.Errorf("take %d: %d pens left, want it refused and 3 left", n, stock.Left("pen"))
		}
	}
	if !stock.Take("pen", 3) {
		t.Error("the last 3 pens were refused")
	}
}
