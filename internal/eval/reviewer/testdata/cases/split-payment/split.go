package shop

// Split is what each of the friends pays, in cents, for 2 to 4 friends. If it
// does not come out even, the first ones pay one cent more.
func (c Cart) Split(friends int) []int {
	open := c.Total()
	parts := make([]int, 0, friends)
	for left := friends; left > 0; left-- {
		part := (open + left - 1) / left // rounded up
		parts = append(parts, part)
		open -= part
	}
	return parts
}
