package workshop

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/market"
)

// TestShotBound: the sell store's bound is the craft stop's, and none off.
func TestShotBound(t *testing.T) {
	r := withShots(loaded(t, 1000, []Item{wielded()}, nil, shotData))
	if n, ok := r.ws.ShotBound(soulshotD); n != shotKept || !ok {
		t.Errorf("bound %d %v, want %d", n, ok, shotKept)
	}
	if _, ok := r.ws.ShotBound(beginners); ok {
		t.Error("a shot it crafts none of is bounded")
	}
	var off *Workshop
	if _, ok := off.ShotBound(soulshotD); ok {
		t.Error("an off workshop bounds a shot")
	}
}

// TestStockRequestOffersAskedShotFirst (#1777): the excess of a product a
// customer asks for stays carried for one town spell's sell sessions, and the
// next stock request banks what is left of it; one nobody asks for, or that is
// no product of the book, is banked at once.
func TestStockRequestOffersAskedShotFirst(t *testing.T) {
	const obj = 40
	banked := []Row{{TemplateID: soulshotD, Count: 10001, Object: obj}}
	// start is the workshop at a load of 70000 with n carried Soulshot D.
	start := func(t *testing.T, book []int32, asked bool) (*rig, func(n int32)) {
		t.Helper()
		r := withShots(loaded(t, 70000, []Item{wielded()}, nil, shotData))
		reg := botclient.NewStoreRegistry([]Point{{X: 4300}}, r.cfg.Travel, 5, 150)
		r.cfg.Market, r.cfg.Stores = reg, reg
		r.ws.d.Market = market.New(market.Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg})
		r.w.Recipes.Dwarven = book
		// The warehouse spares no shot a weapon of the bot charges (shop's Uses).
		r.wh.kept = map[int32]bool{soulshotD: true}
		if asked {
			var p botclient.DemandPiece
			p.SetItem(soulshotD)
			p.SetUnits(1)
			reg.SetDemand(77, []botclient.DemandPiece{p})
		}
		carry := func(n int32) {
			r.w.Apply(botclient.ItemList{Items: []Item{wielded(), stack(obj, soulshotD, n)}}, t0)
		}
		carry(20000)
		return r, carry
	}
	want := func(t *testing.T, r *rig, what string, rows []Row) {
		t.Helper()
		if got := r.ws.stockRequest(t0); !slices.Equal(got.Deposit, rows) {
			t.Errorf("%s: deposit %+v, want %+v", what, got.Deposit, rows)
		}
	}
	product := []int32{shotRcp}
	t.Run("asked", func(t *testing.T) {
		r, _ := start(t, product, true)
		want(t, r, "the first request", nil)
		want(t, r, "the next", banked)
	})
	t.Run("nobody asks", func(t *testing.T) {
		r, _ := start(t, product, false)
		want(t, r, "the first request", banked)
	})
	t.Run("no product of the book", func(t *testing.T) {
		r, _ := start(t, []int32{wsHelmRcp}, true)
		want(t, r, "the first request", banked)
	})
	t.Run("a new excess is offered again", func(t *testing.T) {
		r, carry := start(t, product, true)
		want(t, r, "the first request", nil)
		carry(shotKept / 4) // what it keeps in a bag this heavy
		want(t, r, "all sold", nil)
		carry(20000)
		want(t, r, "a new excess", nil)
		want(t, r, "the next", banked)
		want(t, r, "after a bank", nil)
	})
	t.Run("offered again after a light bag", func(t *testing.T) {
		r, carry := start(t, product, true)
		want(t, r, "the first request", nil)
		r.w.Self.Load = 10000
		carry(1) // all but one sold, the bag under unloadPercent
		want(t, r, "light", nil)
		r.w.Self.Load = 70000
		carry(20000)
		want(t, r, "a new excess", nil)
		want(t, r, "the next", banked)
	})
}
