package shop

// Spread is the part of a voucher that each line of the cart gets, in cents.
// It is in proportion to what the lines cost.
func (c Cart) Spread(voucher int) []int {
	parts := make([]int, len(c))
	total := c.Total()
	voucher = min(voucher, total)
	if voucher <= 0 {
		return parts
	}
	left := voucher
	for i, item := range c {
		parts[i] = voucher * item.Price * item.Count / total
		left -= parts[i]
	}
	// Each line lost less than a cent, so there are fewer cents left than lines.
	for i := range left {
		parts[i]++
	}
	return parts
}
