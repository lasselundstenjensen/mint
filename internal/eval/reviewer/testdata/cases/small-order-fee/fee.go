package shop

const (
	smallOrder    = 2000 // orders below this cost extra, in cents
	smallOrderFee = 300
)

// Fee is what the customer pays on top of the total because the order is
// small, in cents.
func (c Cart) Fee() int {
	if total := c.Total(); total > 0 && total < smallOrder {
		return smallOrderFee
	}
	return 0
}
