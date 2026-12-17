package botclient

// The market's seam: the reference prices a store's rows are capped by, and
// the bounds of a store visit.

// SetMarketPrices puts the reference prices of item templates on m: the price
// a store row is capped by when its list gives none (marketCap).
func SetMarketPrices(m *TravelMap, prices map[int32]int32) { m.prices = prices }

// The bounds of a store visit.
const (
	MarketArrive       = marketArrive
	MarketReplyTimeout = marketReplyTimeout
	VisitClicks        = visitClicks
)
