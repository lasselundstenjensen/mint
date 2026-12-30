package shop

import "testing"

func TestTake(t *testing.T) {
	stock := NewStock(map[string]int{"pen": 3})
	if !stock.Take("pen", 2) || stock.Take("pen", 2) || stock.Left("pen") != 1 {
		t.Errorf("%d pens left, want 1", stock.Left("pen"))
	}
}
