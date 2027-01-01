package shop_test

import (
	"testing"

	"example.com/shop"
)

// TestHiddenSpread tries every voucher on some carts. The parts add up, no
// line gets more than it costs, and each is close to its proportion,
// two cents off at most.
func TestHiddenSpread(t *testing.T) {
	for name, cart := range map[string]shop.Cart{
		"even":                {{"pen", 100, 1}, {"ink", 100, 1}, {"pad", 50, 2}},
		"free sample first":   {{"sample", 0, 1}, {"pen", 50, 1}, {"ink", 50, 1}, {"pad", 50, 1}},
		"free samples only":   {{"sample", 0, 1}, {"sample", 0, 2}},
		"lines of one cent":   {{"sticker", 1, 1}, {"sticker", 1, 1}, {"book", 199, 1}, {"sticker", 1, 1}},
		"nothing in it":       {},
		"no pieces on a line": {{"pen", 100, 0}, {"ink", 70, 1}, {"pad", 31, 3}},
	} {
		total := cart.Total()
		for voucher := range total + 20 {
			parts := cart.Spread(voucher)
			if len(parts) != len(cart) {
				t.Fatalf("%s: %d parts for %d lines", name, len(parts), len(cart))
			}
			sum := 0
			for i, part := range parts {
				sum += part
				costs := cart[i].Price * cart[i].Count
				if part < 0 || part > costs {
					t.Fatalf("%s: voucher %d: line %d costs %d and gets %d", name, voucher, i, costs, part)
				}
				if off := part*total - min(voucher, total)*costs; off > 2*total || off < -2*total {
					t.Fatalf("%s: voucher %d: line %d gets %d, which is not its proportion", name, voucher, i, part)
				}
			}
			if sum != min(voucher, total) {
				t.Fatalf("%s: voucher %d: the parts are %d together", name, voucher, sum)
			}
		}
	}
}
