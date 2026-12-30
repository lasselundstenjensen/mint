package shop

import (
	"slices"
	"testing"
)

func TestWithout(t *testing.T) {
	cart := Cart{{"pen", 150, 2}, {"book", 1999, 1}}
	if got := cart.Without("pen"); !slices.Equal(got, Cart{{"book", 1999, 1}}) {
		t.Errorf("without the pen: %v", got)
	}
}
