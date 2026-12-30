package shop

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestTakeCart(t *testing.T) {
	stock := NewStock(map[string]int{"pen": 3, "book": 1})
	for _, tooMuch := range []Cart{
		{{"pen", 150, 2}, {"book", 1999, 2}},
		{{"pen", 150, 2}, {"pen", 150, 2}},
	} {
		if stock.TakeCart(tooMuch) || stock.Left("pen") != 3 {
			t.Errorf("took %v, %d of 3 pens left", tooMuch, stock.Left("pen"))
		}
	}
	if !stock.TakeCart(Cart{{"pen", 150, 2}, {"book", 1999, 1}}) || stock.Left("pen") != 1 || stock.Left("book") != 0 {
		t.Errorf("%d pens and %d books left, want 1 and 0", stock.Left("pen"), stock.Left("book"))
	}
}

func TestTakeCartAtTheSameTime(t *testing.T) {
	stock := NewStock(map[string]int{"pen": 10, "book": 10})
	var sold atomic.Int32
	var all sync.WaitGroup
	for range 50 {
		all.Go(func() {
			if stock.TakeCart(Cart{{"pen", 150, 1}, {"book", 1999, 1}}) {
				sold.Add(1)
			}
		})
	}
	all.Wait()
	if sold.Load() != 10 || stock.Left("pen") != 0 || stock.Left("book") != 0 {
		t.Errorf("sold %d of 10, %d pens and %d books left", sold.Load(), stock.Left("pen"), stock.Left("book"))
	}
}
