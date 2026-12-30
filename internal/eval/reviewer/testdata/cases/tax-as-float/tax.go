package shop

// Tax is the part of the total that is tax, in cents.
func (c Cart) Tax() int {
	return int(float64(c.Total()) * 0.2)
}
