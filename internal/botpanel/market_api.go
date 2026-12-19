package botpanel

import (
	"net/http"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// marketOf reads the market board of stores, nil without a registry.
func marketOf(stores *botclient.StoreRegistry) func(time.Time) botclient.MarketReport {
	if stores == nil {
		return nil
	}
	return stores.MarketReport
}

// boardView is GET /api/market: the market board at one snapshot (DH2,
// docs/demand-hunts.md). Customers counts the customers with demand,
// WantPieces the wants by workshop and item, Claims the bots' claims on
// them and Stores the open stores.
type boardView struct {
	Enabled    bool           `json:"enabled"`
	Version    uint64         `json:"version"`
	Customers  int            `json:"customers"`
	WantPieces int            `json:"want_pieces"`
	Claims     int            `json:"claims"`
	Stores     int            `json:"stores"`
	Demand     []demandView   `json:"demand"`
	Wants      []wantView     `json:"wants"`
	Listings   []listingView  `json:"listings"`
	Handovers  []handoverView `json:"handovers"`
	// ScrollHunts are the C-grade recipe scrolls' hunt tallies since the
	// process started (#901), absent before the first.
	ScrollHunts []scrollHuntView `json:"scroll_hunts,omitempty"`
}

// scrollHuntView is the demand hunt's tally of one recipe scroll: the hunts
// started for it, the demand parties formed and the copies found.
type scrollHuntView struct {
	ID      int32  `json:"id"`
	Name    string `json:"name"`
	Hunts   uint64 `json:"hunts"`
	Parties uint64 `json:"parties"`
	Found   uint64 `json:"found"`
}

// demandView is the customers' demand of an item: how many want it, the
// units they want and the most any of them pays.
type demandView struct {
	ID        int32  `json:"id"`
	Name      string `json:"name"`
	Customers int    `json:"customers"`
	Units     int64  `json:"units"`
	Most      int64  `json:"most"`
}

// wantView is the workshops' want of an item (DH1): the units, the highest
// price a unit, the workshops and the bots hunting it or with one found,
// by object id.
type wantView struct {
	ID        int32   `json:"id"`
	Name      string  `json:"name"`
	Units     int64   `json:"units"`
	Price     int64   `json:"price"`
	Workshops []int32 `json:"workshops"`
	Hunting   []int32 `json:"hunting"`
	Found     []int32 `json:"found"`
}

// listingView is what the open stores list of an item: the units on sale
// and the lowest price, the units still bought and the highest price, and
// the workshops making it and the lowest fee; each left out when no store
// lists it so.
type listingView struct {
	ID        int32  `json:"id"`
	Name      string `json:"name"`
	SellUnits int64  `json:"sell_units,omitempty"`
	SellPrice int32  `json:"sell_price,omitempty"`
	BuyUnits  int64  `json:"buy_units,omitempty"`
	BuyPrice  int32  `json:"buy_price,omitempty"`
	Crafts    int    `json:"crafts,omitempty"`
	CraftFee  int32  `json:"craft_fee,omitempty"`
}

// handoverView is an open hand-over (docs/crafter-market.md 7.4): crafter
// is left out until claimed, recipe and price for a crafting hand-over,
// which hands items rows instead.
type handoverView struct {
	ID       int    `json:"id"`
	Customer int32  `json:"customer"`
	Crafter  int32  `json:"crafter,omitempty"`
	Recipe   int32  `json:"recipe,omitempty"`
	Price    int32  `json:"price,omitempty"`
	Items    int    `json:"items,omitempty"`
	Town     int    `json:"town"`
	State    string `json:"state"`
}

// marketSummary is the dashboard's market line: the items demanded and the
// customers demanding, the items the workshops want and the claims on
// them, the open stores and the open hand-overs.
type marketSummary struct {
	DemandItems int `json:"demand_items"`
	Customers   int `json:"customers"`
	WantItems   int `json:"want_items"`
	WantClaims  int `json:"want_claims"`
	Stores      int `json:"stores"`
	Handovers   int `json:"handovers"`
}

// boardViewOf is the view of rep, named by cat.
func boardViewOf(rep botclient.MarketReport, cat *Catalog) boardView {
	v := boardView{
		Enabled: true, Version: rep.Version, Customers: rep.Customers, WantPieces: rep.WantPieces, Claims: rep.Claims, Stores: rep.Stores,
		Demand: make([]demandView, 0, len(rep.Demand)), Wants: make([]wantView, 0, len(rep.Wants)),
		Listings: make([]listingView, 0, len(rep.Listings)), Handovers: make([]handoverView, 0, len(rep.Handovers)),
	}
	for _, h := range rep.ScrollHunts {
		v.ScrollHunts = append(v.ScrollHunts, scrollHuntView{ID: h.Item, Name: cat.itemName(h.Item), Hunts: h.Hunts, Parties: h.Parties, Found: h.Found})
	}
	for _, d := range rep.Demand {
		v.Demand = append(v.Demand, demandView{ID: d.Item, Name: cat.itemName(d.Item), Customers: d.Customers, Units: d.Units, Most: d.Most})
	}
	for _, w := range rep.Wants {
		v.Wants = append(v.Wants, wantView{
			ID: w.Item, Name: cat.itemName(w.Item), Units: w.Units, Price: w.Price,
			Workshops: idList(w.Workshops), Hunting: idList(w.Hunting), Found: idList(w.Found),
		})
	}
	for _, l := range rep.Listings {
		v.Listings = append(v.Listings, listingView{
			ID: l.Item, Name: cat.itemName(l.Item), SellUnits: l.SellUnits, SellPrice: l.SellPrice,
			BuyUnits: l.BuyUnits, BuyPrice: l.BuyPrice, Crafts: l.Crafts, CraftFee: l.CraftFee,
		})
	}
	for _, h := range rep.Handovers {
		v.Handovers = append(v.Handovers, handoverView{
			ID: h.ID, Customer: h.Customer, Crafter: h.Crafter, Recipe: h.Recipe, Price: h.Price, Items: h.Items, Town: h.Town, State: h.State,
		})
	}
	return v
}

// idList is l, an empty list for none.
func idList(l []int32) []int32 {
	if l == nil {
		return []int32{}
	}
	return l
}

// summaryOf is the dashboard's market line of rep.
func summaryOf(rep botclient.MarketReport) *marketSummary {
	return &marketSummary{
		DemandItems: len(rep.Demand), Customers: rep.Customers, WantItems: len(rep.Wants), WantClaims: rep.Claims,
		Stores: rep.Stores, Handovers: len(rep.Handovers),
	}
}

// market serves GET /api/market: the market board at one snapshot, read
// from the store registry and never from a bot's brain; {"enabled": false}
// without a registry (no -store).
func (p *Panel) market(w http.ResponseWriter, _ *http.Request) {
	if p.board == nil {
		writeJSON(w, http.StatusOK, map[string]bool{"enabled": false})
		return
	}
	writeJSON(w, http.StatusOK, boardViewOf(p.board(p.now()), p.cfg.Catalog))
}
