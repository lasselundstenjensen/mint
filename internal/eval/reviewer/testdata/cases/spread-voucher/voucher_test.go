package shop

import (
	"slices"
	"testing"
)

func TestSpread(t *testing.T) {
	cart := Cart{{"pen", 100, 1}, {"ink", 100, 1}, {"pad", 50, 2}}
	for voucher, want := range map[int][]int{
		0:   {0, 0, 0},
		30:  {10, 10, 10},
		100: {34, 33, 33},
		200: {67, 67, 66},
		300: {100, 100, 100},
		500: {100, 100, 100}, // more than the cart costs
	} {
		if got := cart.Spread(voucher); !slices.Equal(got, want) {
			t.Errorf("%d spread as %v, want %v", voucher, got, want)
		}
	}
}

func TestSpreadWithFreeSample(t *testing.T) {
	cart := Cart{{"pen", 150, 2}, {"sample", 0, 1}}
	if got := cart.Spread(100); !slices.Equal(got, []int{100, 0}) {
		t.Errorf("spread as %v, want all on the pens", got)
	}
}
