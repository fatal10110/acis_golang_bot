package market

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
)

// TestWorkshopBoughtWant: a workshop that bought the one unit it wants refuses another seller's
// post of it until its next publish asks again, its want staying on the board meanwhile; a want
// of two units takes a second purchase (#1667).
func TestWorkshopBoughtWant(t *testing.T) {
	r, reg := scrollRig(t, adena(100000))
	r.p.Workshop.TownMax = time.Hour
	short := true
	r.m.d.Hooks.HuntShortfall = func() map[int32]bool {
		if !short {
			return nil
		}
		return map[int32]bool{skinTpl: true}
	}
	r.m.d.Trade = trade.New(trade.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Recorder: r.m.d.Recorder, Shop: r.shop})
	units := func() (n int32) {
		v, _ := reg.Snapshot(0, t0)
		for _, w := range v.Wants() {
			if w.Item() == skinTpl {
				n += w.Units()
			}
		}
		return n
	}
	// buys reports whether the workshop claims a seller's post of the skin at its want price.
	seller := holder
	buys := func() bool {
		seller++
		price := int32(r.m.travel().Prices()[skinTpl])
		id := reg.PostItemSale(seller, skinTpl, 0, []int32{selfID}, price, botclient.SaleRosterTTL, t0)
		v, _ := reg.Snapshot(0, t0)
		i := slices.IndexFunc(v.Handovers(), func(h botclient.MarketHandover) bool { return h.ID() == id })
		return r.m.BuysUnits(v.Handovers()[i]) > 0
	}
	r.m.DemandTick(at(time.Second))
	if !buys() || units() != 1 {
		t.Fatalf("after the publish: the board wants %d, want one unit claimed", units())
	}
	r.m.ItemBought(skinTpl, 1, at(2*time.Second))
	if buys() || units() != 1 {
		t.Fatalf("after the purchase: the board wants %d, want the want left and no second claim", units())
	}
	r.m.DemandTick(at(6 * time.Second))
	if buys() || units() != 1 {
		t.Fatalf("before the publish is due: the board wants %d, want no second claim", units())
	}
	r.m.DemandTick(at(11 * time.Second))
	if !buys() || units() != 1 {
		t.Fatalf("at the next publish: the board wants %d, want the shortfall asked again", units())
	}
	// The unit filled the shortfall: the next publish asks for nothing.
	r.m.ItemBought(skinTpl, 1, at(12*time.Second))
	short = false
	r.m.DemandTick(at(time.Minute))
	if buys() || units() != 0 {
		t.Fatalf("with no shortfall: the board wants %d, want none", units())
	}

	two := slices.Clone(r.m.hunt.pubSent)
	var w botclient.WantPiece
	w.SetItem(skinTpl)
	w.SetUnits(2)
	w.SetPrice(int64(r.m.travel().Prices()[skinTpl]))
	r.m.hunt.pubSent = append(two, w)
	r.m.ItemBought(skinTpl, 1, at(time.Minute))
	if !buys() {
		t.Fatal("after one of two: want the second claimed")
	}
	r.m.ItemBought(skinTpl, 1, at(time.Minute))
	if buys() {
		t.Fatal("after both: want no third claim")
	}
}

// TestWorkshopSecondUnit runs both sides on one board, the workshop's end of a trade before the
// seller's next decision: the next unit sells while the shortfall lasts, and the post after the
// purchase that filled it ends at the publish (#1667).
func TestWorkshopSecondUnit(t *testing.T) {
	r, reg := scrollRig(t, adena(100000))
	r.p.Workshop.TownMax = time.Hour
	short := true
	r.m.d.Hooks.HuntShortfall = func() map[int32]bool {
		if !short {
			return nil
		}
		return map[int32]bool{skinTpl: true}
	}
	r.m.d.Trade = trade.New(trade.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Recorder: r.m.d.Recorder, Shop: r.shop})
	h := newTradeRig(t, reg, holder, adena(1000), botclient.Item{ObjectID: holdObj, TemplateID: skinTpl, Count: 5})
	h.tm.Prices()[skinTpl] = r.m.travel().Prices()[skinTpl]
	hk := h.tr.Hooks()
	hk.PostItemSale, hk.ItemSaleOver, hk.ItemSaleStands = h.m.PostItemSale, h.m.ItemSaleOver, h.m.ItemSaleStands
	h.publishAt(workshopListing(selfID, 0), 0)
	r.m.DemandTick(at(time.Second))
	h.arrive()
	state := func(now time.Time) botclient.MarketHandover {
		t.Helper()
		v, _ := reg.Snapshot(0, now)
		i := slices.IndexFunc(v.Handovers(), func(e botclient.MarketHandover) bool { return e.ID() == h.tr.Hand().ID })
		if i < 0 {
			t.Fatalf("hand-over %d is off the board: %v", h.tr.Hand().ID, v.Handovers())
		}
		return v.Handovers()[i]
	}
	// sold has the workshop buy the posted unit, its brain first, and the holder post again.
	sold := func(now time.Time) {
		t.Helper()
		id := h.tr.Hand().ID
		if !reg.ClaimHandover(id, selfID, 0, now) || !reg.ReadyHandover(id, selfID, botclient.Point{}, now) {
			t.Fatal("the workshop could not claim the sale")
		}
		reg.DoneHandover(id, selfID, now)
		r.m.ItemBought(skinTpl, 1, now)
		h.m.ItemSaleOver(skinTpl, 1)
		h.tr.DropHandover("sold")
		if _, ok := h.tr.HandoverRule(now); !ok || h.tr.Hand().ID == id || h.tr.Hand().Sale != skinTpl {
			t.Fatalf("after the sale: held %v, hand %+v, want the next unit posted", ok, h.tr.Hand())
		}
	}

	if got := h.sale(at(2 * time.Second)); got != skinTpl {
		t.Fatalf("first post %d, want the skin", got)
	}
	sold(at(4 * time.Second))
	if r.m.BuysUnits(state(at(4*time.Second))) > 0 {
		t.Fatal("the workshop claims the next unit before its publish")
	}
	r.m.DemandTick(at(10 * time.Second))
	if _, ok := h.tr.HandoverRule(at(11 * time.Second)); !ok || r.m.BuysUnits(state(at(11*time.Second))) == 0 {
		t.Fatal("the shortfall lasts: want the post standing and claimed")
	}
	// The second unit fills the shortfall.
	sold(at(12 * time.Second))
	short = false
	third := h.tr.Hand().ID
	if _, ok := h.tr.HandoverRule(at(13 * time.Second)); !ok || h.tr.Hand().ID != third {
		t.Fatalf("before the publish: hand %+v, want the third post waiting", h.tr.Hand())
	}
	r.m.DemandTick(at(20 * time.Second))
	if _, ok := h.tr.HandoverRule(at(20 * time.Second)); ok || h.tr.Hand().ID != 0 {
		t.Fatalf("after the publish: held %v, hand %+v, want the post ended", ok, h.tr.Hand())
	}
	if v, _ := reg.Snapshot(0, at(20*time.Second)); slices.ContainsFunc(v.Handovers(), func(e botclient.MarketHandover) bool { return e.ID() == third }) {
		t.Fatal("the third post stayed on the board")
	}
}
