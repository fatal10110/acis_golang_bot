package gear

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The price of a piece (the present market_listing.go's piecePrice, pieceCost,
// pieceSpend, planPieces, shopPlan and shopGoal): the merchants' cheapest base price,
// else what the market (Hooks.Listings) or an exchange list (Hooks.ExchangeOffer)
// asks. The market and the exchange are above gear in the layer order, so both come
// in as hooks; with both off a piece is priced by merchants alone and the plan ranks
// what they sell.

// listings are the market's prices and store-only pieces (Hooks.Listings): none
// without the hook.
func (g *Gear) listings() (prices map[int32]int64, items []int32) {
	if g.d.Hooks.Listings == nil {
		return nil, nil
	}
	return g.d.Hooks.Listings()
}

// exchangeOffer is the cheapest priced exchange row that makes gear template id
// (Hooks.ExchangeOffer): none without the hook.
func (g *Gear) exchangeOffer(id int32) (Offer, bool) {
	if g.d.Hooks.ExchangeOffer == nil {
		return Offer{}, false
	}
	return g.d.Hooks.ExchangeOffer(id)
}

// viaExchange reports whether gear template id is got at an exchange list
// (Hooks.ViaExchange): false without the hook.
func (g *Gear) viaExchange(id int32) bool {
	return g.d.Hooks.ViaExchange != nil && g.d.Hooks.ViaExchange(id)
}

// PiecePrice is the price of one of gear template id (pieceCost); 0 when it is
// unpriced. Off: 0.
func (g *Gear) PiecePrice(id int32) int64 {
	if !g.on() || g.travel() == nil {
		return 0
	}
	return g.piecePrice(id)
}

func (g *Gear) piecePrice(id int32) int64 {
	p, _ := g.pieceCost(id)
	return p
}

// pieceCost is the price of one of gear template id: the merchants' cheapest base
// price, else the lower of its market price and the price of its cheapest priced
// exchange row (exchangeOffer, docs/multisell.md section 3): the adena the row still
// takes and the carried crystals' opportunity cost. ok is false when nothing prices
// it.
func (g *Gear) pieceCost(id int32) (int64, bool) {
	if p := g.travel().Cheapest()[id]; p > 0 {
		return int64(p), true
	}
	prices, _ := g.listings()
	market := prices[id]
	if o, ok := g.exchangeOffer(id); ok && (market <= 0 || o.Cost <= market) {
		return o.Cost, true
	}
	return market, market > 0
}

// pieceSpend is the adena one of gear template id still takes (pieceCost without the
// carried crystals' opportunity cost): what an affordability test weighs against the
// adena.
func (g *Gear) pieceSpend(id int32) (int64, bool) {
	if g.travel().Cheapest()[id] <= 0 && g.viaExchange(id) {
		o, _ := g.exchangeOffer(id)
		return o.Spend, true
	}
	return g.pieceCost(id)
}

// storeOnly reports whether gear template id is priced by the stores alone: no
// merchant sells it.
func (g *Gear) storeOnly(id int32) bool { return g.travel().Cheapest()[id] <= 0 }

// planPieces are the gear templates the gear plan ranks: the ones merchants sell
// (ShopGear), then the store-only ones listed (Hooks.Listings), then the pieces the
// exchange lists make that no merchant sells nor store lists: for a class wielding
// duals (view.DualsOn) the dual swords of list 1001 (DualGear), and the luxury lists'
// (LuxuryGear); those two are appended whatever the hooks say (as in the present
// planPieces) and pieceCost drops them later as unpriced, so with no market and no
// exchange the plan is what merchants sell.
func (g *Gear) planPieces() []int32 {
	m := g.travel()
	_, items := g.listings()
	var made []int32
	if view.DualsOn(g.d.Persona, m, g.class()) {
		made = slices.Clone(m.DualGear())
	}
	cheapest := m.Cheapest()
	made = slices.DeleteFunc(append(made, m.LuxuryGear()...), func(id int32) bool {
		return cheapest[id] > 0 || slices.Contains(items, id)
	})
	if len(items) == 0 && len(made) == 0 {
		return m.ShopGear()
	}
	return slices.Concat(m.ShopGear(), items, made)
}

// PlanPieces are the gear templates the gear plan ranks (planPieces). Off: none.
func (g *Gear) PlanPieces() []int32 {
	if !g.on() || g.travel() == nil {
		return nil
	}
	return g.planPieces()
}

// ShopPlan is Plan kept to what merchants sell, the plan the shop errand and the
// supply trip read: no store-only piece, and no piece of a planned set with one, which
// the market errand buys first; merchant pieces of the other slots go on, and a piece
// got at an exchange list (Hooks.ViaExchange), whose gear ingredients merchants sell.
// Off: none.
func (g *Gear) ShopPlan() (ids, set []int32) {
	if !g.on() {
		return nil, nil
	}
	return g.shopPlan()
}

func (g *Gear) shopPlan() (ids, set []int32) {
	ids, set = g.gearPlan()
	if _, items := g.listings(); len(items) == 0 {
		return ids, set
	}
	mixed := slices.ContainsFunc(set, g.storeOnly)
	ids = slices.DeleteFunc(slices.Clone(ids), func(id int32) bool {
		return g.storeOnly(id) && !g.viaExchange(id) || mixed && slices.Contains(set, id)
	})
	if mixed {
		set = nil
	}
	return ids, set
}

// ShopGoal is Goal of ShopPlan: the merchant upgrade a supply trip fetches. Off: none.
func (g *Gear) ShopGoal() []int32 {
	if !g.on() {
		return nil
	}
	ids, set := g.shopPlan()
	switch {
	case len(ids) == 0:
		return nil
	case slices.Contains(set, ids[0]):
		return set
	}
	return ids[:1]
}
