package shop

import "fmt"

// PriceList is one line per item with the price of one piece in euros.
func PriceList(items []Item) string {
	list := ""
	for _, item := range items {
		list += fmt.Sprintf("%s: %d.%d\n", item.Name, item.Price/100, item.Price%100)
	}
	return list
}
