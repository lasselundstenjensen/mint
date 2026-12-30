package shop

// MemberTotal is what a member pays for the cart, in cents.
func (c Cart) MemberTotal() int {
	return c.Total() * 95 / 100
}
