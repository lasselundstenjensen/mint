package shop

import "testing"

func TestTakeCart(t *testing.T) {
	stock := NewStock(map[string]int{"pen": 3, "book": 1})
	if stock.TakeCart(Cart{{"pen", 150, 2}, {"book", 1999, 2}}) || stock.Left("pen") != 3 {
		t.Errorf("a book is missing, but %d of 3 pens are left", stock.Left("pen"))
	}
	if !stock.TakeCart(Cart{{"pen", 150, 2}, {"book", 1999, 1}}) || stock.Left("pen") != 1 || stock.Left("book") != 0 {
		t.Errorf("%d pens and %d books left, want 1 and 0", stock.Left("pen"), stock.Left("book"))
	}
}
