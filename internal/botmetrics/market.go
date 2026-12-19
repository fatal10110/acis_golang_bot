package botmetrics

import "sync/atomic"

// The crafter market counters (docs/crafter-market.md section 9). The two
// labeled ones are keyed by a label of a fixed set; Snapshot holds every
// label of a set.
var (
	// marketStoreKinds label Snapshot.MarketStoreSessions.
	marketStoreKinds = [...]string{StoreKindSell, StoreKindBuy, StoreKindManufacture}
	// marketOrderOutcomes label Snapshot.MarketOrders.
	marketOrderOutcomes = [...]string{OrderMade, OrderFailed, OrderMissing, OrderNoAdena, OrderNoMP, OrderSilent}
)

// The kind labels of Snapshot.MarketStoreSessions: the private store a
// bot opened, a sell store (loot or products), a buy store or a workshop.
const (
	StoreKindSell        = "sell"
	StoreKindBuy         = "buy"
	StoreKindManufacture = "manufacture"
)

// The outcome labels of Snapshot.MarketOrders, the orders a bot placed at
// a workshop as a customer by what the server answered: the item made or
// the craft failed (the server took the fee and the materials), the
// workshop's materials or the customer's adena or MP short, or no outcome
// message before the order's reply.
const (
	OrderMade    = "made"
	OrderFailed  = "failed"
	OrderMissing = "missing"
	OrderNoAdena = "no_adena"
	OrderNoMP    = "no_mp"
	OrderSilent  = "silent"
)

// marketCounters are one bot's market counters, the labeled ones indexed
// like their label sets.
type marketCounters struct {
	sessions [len(marketStoreKinds)]atomic.Uint64
	orders   [len(marketOrderOutcomes)]atomic.Uint64
	sells    atomic.Uint64
	peeks    atomic.Uint64
}

// marketSums are the market counters summed over the bots.
type marketSums struct {
	sessions     [len(marketStoreKinds)]uint64
	orders       [len(marketOrderOutcomes)]uint64
	sells, peeks uint64
}

func (s *marketSums) add(c *marketCounters) {
	for i := range c.sessions {
		s.sessions[i] += c.sessions[i].Load()
	}
	for i := range c.orders {
		s.orders[i] += c.orders[i].Load()
	}
	s.sells += c.sells.Load()
	s.peeks += c.peeks.Load()
}

// fold adds src's counters to c.
func (c *marketCounters) fold(src *marketCounters) {
	for i := range src.sessions {
		c.sessions[i].Add(src.sessions[i].Load())
	}
	for i := range src.orders {
		c.orders[i].Add(src.orders[i].Load())
	}
	c.sells.Add(src.sells.Load())
	c.peeks.Add(src.peeks.Load())
}

// fill stores the sums in snap, every label present.
func (s *marketSums) fill(snap *Snapshot) {
	snap.MarketStoreSessions = labeled(marketStoreKinds[:], s.sessions[:])
	snap.MarketOrders = labeled(marketOrderOutcomes[:], s.orders[:])
	snap.MarketStoreSells = s.sells
	snap.MarketPeeks = s.peeks
}

// MarketStoreSession records a private store the bot opened, by kind
// (StoreKindSell, StoreKindBuy, StoreKindManufacture); another kind counts
// nothing.
func (b *Bot) MarketStoreSession(kind string) {
	if b != nil {
		count(marketStoreKinds[:], b.market.sessions[:], kind)
	}
}

// MarketOrder records an order the bot placed at a workshop by outcome
// (OrderMade ... OrderSilent); another outcome counts nothing.
func (b *Bot) MarketOrder(outcome string) {
	if b != nil {
		count(marketOrderOutcomes[:], b.market.orders[:], outcome)
	}
}

// MarketStoreSell records a row of the bot's sell store that sold units,
// loot, valuables or products.
func (b *Bot) MarketStoreSell() {
	if b != nil {
		b.market.sells.Add(1)
	}
}

// MarketPeek records a visit to a store the bot started to read its list.
func (b *Bot) MarketPeek() {
	if b != nil {
		b.market.peeks.Add(1)
	}
}

// MarketBoard is the market board's gauges (DH2, docs/demand-hunts.md): the
// items the customers demand and the customers with any demand, the
// workshops' wants by workshop and item (DH1) and the bots' claims on them.
type MarketBoard struct {
	DemandItems     int `json:"demand_items"`
	DemandCustomers int `json:"demand_customers"`
	WorkshopWants   int `json:"workshop_wants"`
	WantClaims      int `json:"want_claims"`
	// ScrollHunts are the demand hunt's tallies of the C-grade recipe
	// scrolls since the process started (#901), those hunted, formed for or
	// found at least once, by scroll; absent before the first.
	ScrollHunts []ScrollHunt `json:"scroll_hunts,omitempty"`
}

// ScrollHunt is the demand hunt's tally of one recipe scroll: the hunts
// started for it (spot claims), the demand parties formed and the copies
// found.
type ScrollHunt struct {
	Item    int32  `json:"item"`
	Name    string `json:"name"`
	Hunts   uint64 `json:"hunts"`
	Parties uint64 `json:"parties"`
	Found   uint64 `json:"found"`
}

// SetMarketBoard makes Handler serve the market board's gauges read from
// read, which must be safe for concurrent use. Without it they stay zero.
func (r *Registry) SetMarketBoard(read func() MarketBoard) {
	r.marketBoard.Store(&read)
}

// marketGauges are the market board's gauges, zero without a source.
func (r *Registry) marketGauges() MarketBoard {
	if read := r.marketBoard.Load(); read != nil {
		return (*read)()
	}
	return MarketBoard{}
}
