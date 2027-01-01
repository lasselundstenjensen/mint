package shop

import (
	"slices"
	"testing"
)

func TestSplit(t *testing.T) {
	for _, c := range []struct {
		total, friends int
		want           []int
	}{
		{900, 3, []int{300, 300, 300}},
		{100, 3, []int{34, 33, 33}},
		{1001, 2, []int{501, 500}},
		{1003, 4, []int{251, 251, 251, 250}},
		{1002, 4, []int{251, 251, 250, 250}},
		{2, 4, []int{1, 1, 0, 0}},
	} {
		if got := (Cart{{"gift", c.total, 1}}).Split(c.friends); !slices.Equal(got, c.want) {
			t.Errorf("%d for %d friends: %v, want %v", c.total, c.friends, got, c.want)
		}
	}
}
