package market

import "time"

// What the recipe project reads down into the market that was unexported (docs/new-brain/project.md):
// the customer sale's reads, which the project's sale town (saleTown) counts like the scroll sale's.
// Each is nil-safe: a nil Market is the feature off.

// ItemSaleOn reports whether the bot may post a customer sale of an item (itemSaleOn). Off: false.
func (m *Market) ItemSaleOn() bool { return m.on() && m.itemSaleOn() }

// SaleItems are the templates of the carried items the bot may post a customer sale of, lowest first
// (saleItems). Off: none.
func (m *Market) SaleItems() []int32 {
	if !m.on() || m.travel() == nil {
		return nil
	}
	return m.saleItems()
}

// ItemBuyers are the buyers a customer sale of item in town names at now, and its price (itemBuyers).
// Off: none, 0.
func (m *Market) ItemBuyers(item int32, town int, now time.Time) ([]int32, int64) {
	if !m.on() {
		return nil, 0
	}
	return m.itemBuyers(item, town, now)
}

// MerchantPays is what a merchant pays for one item template t (merchantPays). Off: 0.
func (m *Market) MerchantPays(t int32) int64 {
	if !m.on() || m.travel() == nil {
		return 0
	}
	return m.merchantPays(t)
}
