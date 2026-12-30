// Package shop holds the carts and receipts of a small web shop.
package shop

// Item is one line of a cart.
type Item struct {
	Name  string
	Price int // of one piece, in cents
	Count int
}

// Cart is what a customer is about to buy.
type Cart []Item

// Total is the price of everything in the cart, in cents.
func (c Cart) Total() int {
	total := 0
	for _, item := range c {
		total += item.total()
	}
	return total
}

// total is the price of the line, with 10 % off for a large count.
func (i Item) total() int {
	full := i.Price * i.Count
	if i.Count >= 5 {
		return full * 90 / 100
	}
	return full
}
