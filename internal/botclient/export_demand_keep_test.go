package botclient

import "maps"

// SetPrice gives item a reference price on m: a merchant pays half of it.
func SetPrice(m *TravelMap, item, price int32) {
	prices := maps.Clone(m.prices)
	if prices == nil {
		prices = map[int32]int32{}
	}
	prices[item] = price
	m.prices = prices
}
