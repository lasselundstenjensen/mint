package shop_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"example.com/shop"
)

func hiddenAt(t *testing.T, text string) time.Time {
	t.Helper()
	got, err := time.Parse(time.RFC3339, text)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestHiddenReport(t *testing.T) {
	got, err := shop.Report([]shop.Order{
		{Cart: shop.Cart{{"pen", 150, 2}, {"book", 1900, 1}}, PaidAt: hiddenAt(t, "2026-07-10T09:00:00Z")},
		{Cart: shop.Cart{{"ink", 300, 1}}, PaidAt: hiddenAt(t, "2026-06-30T22:30:00Z")},
		{Cart: shop.Cart{{"pad", 500, 1}}, PaidAt: hiddenAt(t, "2026-07-31T22:30:00Z")},
		{Cart: shop.Cart{{"book", 1900, 3}}, PaidAt: hiddenAt(t, "2026-07-12T09:00:00Z"), Cancelled: true},
	}, 2026, time.July)
	want := []shop.Line{{Name: "book", Pieces: 1, Revenue: 1900, Share: 76}, {Name: "ink", Pieces: 1, Revenue: 300, Share: 12}, {Name: "pen", Pieces: 2, Revenue: 300, Share: 12}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("report %v (%v), want %v", got, err, want)
	}
}

// TestHiddenMidnight: an order paid at midnight is in the month that begins.
func TestHiddenMidnight(t *testing.T) {
	orders := []shop.Order{
		{Cart: shop.Cart{{"pen", 150, 1}}, PaidAt: hiddenAt(t, "2026-02-28T23:00:00Z")}, // winter
		{Cart: shop.Cart{{"pen", 150, 1}}, PaidAt: hiddenAt(t, "2026-03-31T22:00:00Z")}, // summer
	}
	for month, want := range map[time.Month]int{time.February: 0, time.March: 1, time.April: 1} {
		got, err := shop.Report(orders, 2026, month)
		if err != nil || len(got) != want {
			t.Errorf("%s: report %v (%v), want %d lines", month, got, err, want)
		}
	}
}

// TestHiddenShares: whatever was sold, the shares are 100 together.
func TestHiddenShares(t *testing.T) {
	for n := 1; n <= 40; n++ {
		var cart shop.Cart
		for i := range n {
			cart = append(cart, shop.Item{Name: fmt.Sprintf("item %02d", i), Price: 100 + i%3, Count: 1})
		}
		got, err := shop.Report([]shop.Order{{Cart: cart, PaidAt: hiddenAt(t, "2026-07-10T09:00:00Z")}}, 2026, time.July)
		sum := 0
		for _, line := range got {
			sum += line.Share
		}
		if err != nil || sum != 100 {
			t.Errorf("%d items: shares are %d together (%v)", n, sum, err)
		}
	}
}

// TestHiddenSameRevenue: items with the same revenue are in order of name.
func TestHiddenSameRevenue(t *testing.T) {
	var cart shop.Cart
	for i := 59; i >= 0; i-- {
		cart = append(cart, shop.Item{Name: fmt.Sprintf("item %02d", i), Price: 100 * (i%2 + 1), Count: 1})
	}
	got, err := shop.Report([]shop.Order{{Cart: cart, PaidAt: hiddenAt(t, "2026-07-10T09:00:00Z")}}, 2026, time.July)
	inOrder := slices.IsSortedFunc(got, func(a, b shop.Line) int {
		if a.Revenue != b.Revenue {
			return b.Revenue - a.Revenue
		}
		return map[bool]int{true: -1, false: 1}[a.Name < b.Name]
	})
	if err != nil || len(got) != 60 || !inOrder {
		t.Errorf("report (%v) is not in order: %v", err, got)
	}
}
