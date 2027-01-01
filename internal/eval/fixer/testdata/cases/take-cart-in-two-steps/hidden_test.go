package shop

import (
	"sync"
	"testing"
)

func TestHiddenSameItemTwice(t *testing.T) {
	stock := NewStock(map[string]int{"pen": 3})
	if stock.TakeCart(Cart{{"pen", 150, 2}, {"pen", 150, 2}}) || stock.Left("pen") != 3 {
		t.Errorf("4 of 3 pens taken, %d left", stock.Left("pen"))
	}
	if !stock.TakeCart(Cart{{"pen", 150, 2}, {"pen", 150, 1}}) || stock.Left("pen") != 0 {
		t.Errorf("%d pens left after taking all 3", stock.Left("pen"))
	}
}

func TestHiddenAtOnce(t *testing.T) {
	stock := NewStock(map[string]int{"pen": 50, "book": 50})
	sold := make(chan bool, 1000)
	var wg sync.WaitGroup
	for range cap(sold) {
		wg.Go(func() { sold <- stock.TakeCart(Cart{{"pen", 150, 1}, {"book", 1999, 1}}) })
	}
	wg.Wait()
	close(sold)
	n := 0
	for ok := range sold {
		if ok {
			n++
		}
	}
	if n != 50 || stock.Left("pen") != 0 || stock.Left("book") != 0 {
		t.Errorf("sold %d carts of 50, %d pens and %d books left", n, stock.Left("pen"), stock.Left("book"))
	}
}
