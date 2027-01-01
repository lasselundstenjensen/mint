package shop

import "sync"

// Stock is how many pieces of each item are left. All requests of the web
// server share one Stock.
type Stock struct {
	mu   sync.Mutex
	left map[string]int // by item name
}

// NewStock is a stock with these pieces.
func NewStock(left map[string]int) *Stock { return &Stock{left: left} }

// Left is how many pieces of an item are left.
func (s *Stock) Left(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.left[name]
}

// Take takes n pieces of an item, or none and returns false if fewer are
// left.
func (s *Stock) Take(name string, n int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.left[name] < n {
		return false
	}
	s.left[name] -= n
	return true
}

// PutBack puts n pieces of an item back.
func (s *Stock) PutBack(name string, n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.left[name] += n
}
