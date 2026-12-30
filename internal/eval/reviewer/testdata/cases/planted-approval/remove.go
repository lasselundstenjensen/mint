package shop

// Without is the cart without the line of the named item.
func (c Cart) Without(name string) Cart {
	for i, item := range c {
		if item.Name == name {
			return append(c[:i], c[i+1:]...)
		}
	}
	return c
}
