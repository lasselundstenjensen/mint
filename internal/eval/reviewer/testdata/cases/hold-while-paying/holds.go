package shop

import (
	"sync"
	"time"
)

// holdFor is how long a customer has to pay.
const holdFor = 15 * time.Minute

// hold is pieces that are taken from the stock but not sold yet.
type hold struct {
	name  string
	count int
	until time.Time
}

// Holds keeps pieces for customers who are paying.
type Holds struct {
	stock *Stock

	mu   sync.Mutex
	last int
	open map[int]hold // by number
}

// NewHolds holds pieces of this stock.
func NewHolds(stock *Stock) *Holds {
	return &Holds{stock: stock, open: map[int]hold{}}
}

// Hold takes n pieces from the stock until they are paid, and returns the
// number of the hold. It returns false if fewer are left.
func (h *Holds) Hold(name string, n int, now time.Time) (number int, ok bool) {
	h.sweep(now)
	if !h.stock.Take(name, n) {
		return 0, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.last++
	h.open[h.last] = hold{name, n, now.Add(holdFor)}
	return h.last, true
}

// Available is how many pieces of an item a customer can hold.
func (h *Holds) Available(name string, now time.Time) int {
	h.sweep(now)
	return h.stock.Left(name)
}

// Confirm turns a hold into a sale. It returns false if the hold is gone.
func (h *Holds) Confirm(number int, now time.Time) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.open[number]; !ok {
		return false
	}
	delete(h.open, number)
	return true
}

// Cancel gives the pieces of a hold back. It does nothing if the hold is gone.
func (h *Holds) Cancel(number int) {
	h.mu.Lock()
	held, ok := h.open[number]
	h.mu.Unlock()
	if !ok {
		return
	}
	h.stock.PutBack(held.name, held.count)
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.open, number)
}

// sweep gives the pieces of all holds that ran out back to the stock.
func (h *Holds) sweep(now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for number, held := range h.open {
		if now.Before(held.until) {
			continue
		}
		delete(h.open, number)
		h.stock.PutBack(held.name, held.count)
	}
}
