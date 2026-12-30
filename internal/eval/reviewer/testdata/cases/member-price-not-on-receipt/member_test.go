package shop

import "testing"

func TestMemberTotal(t *testing.T) {
	for price, want := range map[int]int{0: 0, 100: 95, 1999: 1899} {
		if got := (Cart{{"book", price, 1}}).MemberTotal(); got != want {
			t.Errorf("members pay %d for %d, want %d", got, price, want)
		}
	}
}
