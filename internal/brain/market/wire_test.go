package market

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/inspect"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
)

// TestWire sets every hook of the packages below that the market owns and none of the
// shop's goal, which gear owns, and registers the market's wants and keeps in the list.
func TestWire(t *testing.T) {
	r := newRig(t, func(p *botclient.Persona) { p.Supply.Extra = nil }, adena(1000000), carriedX, carriedY, carriedZ)
	r.useWarehouse()
	r.useGear()
	r.m.chain.seen = map[int32]seenWorkshop{crafter: {fees: allChainFee, maxMP: 500, read: t0}}
	r.m.ChainTick(t0)
	g := gear.New(gear.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Shop: r.shop, Meter: r.meter})
	st := shots.New(shots.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Meter: r.meter})
	ms := multisell.New(multisell.Deps{World: r.w, Persona: r.p, Cfg: r.cfg})
	in := inspect.New(inspect.Deps{World: r.w})
	var list needs.List
	r.m.Wire(g, st, ms, r.wh, in, &list, 7)

	if g.Hooks().Listings == nil || st.Hooks().MarketPrices == nil || ms.Hooks().MarketPrice == nil || r.wh.Hooks().QueueChain == nil || in.Hooks().Market == nil {
		t.Fatal("a hook the market owns is not set")
	}
	if r.shop.Hooks().ShopGoal != nil {
		t.Error("the market set the shop's goal, which gear owns")
	}
	r.m.Listing(listOf(seller, 0, lesserRow(9, 5, 90)), t0)
	r.m.ListingsTick(t0)
	if got := ms.Hooks().MarketPrice(lesser); got != r.m.Price(lesser) || got != 90 {
		t.Errorf("MarketPrice = %d, want the market's 90", got)
	}
	if got := st.Hooks().MarketPrices(); got[lesser] != 90 {
		t.Errorf("MarketPrices = %v, want the lesser's 90", got)
	}
	if prices, _ := g.Hooks().Listings(); prices[lesser] != 90 {
		t.Errorf("Listings = %v, want the lesser's 90", prices)
	}
	if in.Hooks().Market() {
		t.Error("inspect reads a visit that is not running")
	}
	atWorkshop(t, r, 300)
	if !in.Hooks().Market() {
		t.Error("inspect does not read the visit under way")
	}
	// The list holds the chain's keeps.
	if !list.Keeps(chainX) || list.Keeps(adenaID) {
		t.Error("the list does not keep exactly the chain's materials")
	}
}

// TestWireOff holds that a nil package is that feature off, with nothing to set, and a nil
// Market wires nothing.
func TestWireOff(t *testing.T) {
	r := newChainRig(t)
	var list needs.List
	r.m.Wire(nil, nil, nil, nil, nil, &list, 0)
	r.m.Wire(nil, nil, nil, nil, nil, nil, 0)
	var m *Market
	m.Wire(gear.New(gear.Deps{}), nil, nil, nil, nil, &list, 0)
}

// TestChainWants gives the shop the chain's base materials a spawned merchant sells, at the
// chain tier, and the others to ChainLacks(false); once carried, the want is spent.
func TestChainWants(t *testing.T) {
	r := newRig(t, func(p *botclient.Persona) { p.Supply.Extra = nil }, adena(1000000))
	r.useGear()
	r.m.chain.seen = map[int32]seenWorkshop{crafter: {fees: allChainFee, maxMP: 500, read: t0}}
	r.m.ChainTick(t0)
	var list needs.List
	list.Add(needs.Provider{Feature: Feature, Wants: r.m.Wants, Keeps: r.m.Keeps})
	got := list.Wants()
	if len(got) != 1 || got[0].Item != chainX || got[0].Count != 2 || got[0].Tier != needs.TierChain || got[0].Feature != Feature {
		t.Fatalf("wants %+v, want the two X at the chain tier", got)
	}
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1000000), carriedX}}, t0)
	if got := list.Wants(); len(got) != 0 {
		t.Fatalf("wants %+v after carrying the X, want none", got)
	}
	if lacks := r.m.ChainLacks(false); len(lacks) != 2 || lacks[0].Item != chainY || lacks[1].Item != chainZ {
		t.Fatalf("ChainLacks(false) = %v, want Y and Z", lacks)
	}
}
