package shop

// TakeCart takes all pieces in the cart, or none and returns false if any
// are missing.
func (s *Stock) TakeCart(c Cart) bool {
	need := map[string]int{}
	for _, item := range c {
		need[item.Name] += item.Count
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for name, n := range need {
		if s.left[name] < n {
			return false
		}
	}
	for name, n := range need {
		s.left[name] -= n
	}
	return true
}
