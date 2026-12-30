package shop

// Pieces is how many pieces are in the cart, over all lines.
func (c Cart) Pieces() int {
	pieces := 0
	for _, item := range c {
		pieces += item.Count
	}
	return pieces
}
