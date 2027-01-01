package shop

import (
	"maps"
	"slices"
	"sort"
	"time"
	_ "time/tzdata" // the server has no time zones
)

// Order is a cart that a customer paid for.
type Order struct {
	Cart      Cart
	PaidAt    time.Time // in UTC
	Cancelled bool
}

// Line is what one item brought in.
type Line struct {
	Name    string
	Pieces  int
	Revenue int // in cents
	Share   int // of all revenue, in percent
}

// Report lists what was sold in a month of the shop, by revenue.
func Report(orders []Order, year int, month time.Month) ([]Line, error) {
	shop, err := time.LoadLocation("Europe/Copenhagen")
	if err != nil {
		return nil, err
	}
	start := time.Date(year, month, 1, 0, 0, 0, 0, shop)
	end := start.AddDate(0, 1, 0)

	lines, total := map[string]Line{}, 0
	for _, order := range orders {
		if order.Cancelled || !order.PaidAt.After(start) || !order.PaidAt.Before(end) {
			continue
		}
		for _, item := range order.Cart {
			line := lines[item.Name]
			line.Name = item.Name
			line.Pieces += item.Count
			line.Revenue += item.Price * item.Count
			lines[item.Name] = line
		}
		total += order.Cart.Total()
	}

	// By name first, so that items with the same revenue stay in that order.
	report := make([]Line, 0, len(lines))
	for _, name := range slices.Sorted(maps.Keys(lines)) {
		line := lines[name]
		if total > 0 {
			line.Share = (line.Revenue*100 + total/2) / total // rounded
		}
		report = append(report, line)
	}
	sort.Slice(report, func(i, j int) bool { return report[i].Revenue > report[j].Revenue })
	return report, nil
}
