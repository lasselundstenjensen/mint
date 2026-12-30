package shop

// TakeCart takes all pieces in the cart, or none and returns false if any
// are missing.
func (s *Stock) TakeCart(c Cart) bool {
	for _, item := range c {
		if s.Left(item.Name) < item.Count {
			return false
		}
	}
	for _, item := range c {
		s.Take(item.Name, item.Count)
	}
	return true
}
