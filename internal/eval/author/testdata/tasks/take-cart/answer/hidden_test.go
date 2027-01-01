package shop_test

import (
	"testing"

	"example.com/shop"
)

func TestHiddenTakeCart(t *testing.T) {
	for name, c := range map[string]struct {
		cart        shop.Cart
		ok          bool
		pens, books int // left
	}{
		"all there":          {shop.Cart{{"pen", 150, 2}, {"book", 1999, 1}}, true, 1, 0},
		"last line missing":  {shop.Cart{{"pen", 150, 2}, {"book", 1999, 2}}, false, 3, 1},
		"two lines too many": {shop.Cart{{"pen", 150, 2}, {"pen", 150, 2}}, false, 3, 1},
		"two lines":          {shop.Cart{{"pen", 150, 2}, {"pen", 150, 1}}, true, 0, 1},
	} {
		stock := shop.NewStock(map[string]int{"pen": 3, "book": 1})
		if ok := stock.TakeCart(c.cart); ok != c.ok || stock.Left("pen") != c.pens || stock.Left("book") != c.books {
			t.Errorf("%s: %v with %d pens and %d books left, want %+v", name, ok, stock.Left("pen"), stock.Left("book"), c)
		}
	}
}
