package market

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
)

// TestWorkshopBoughtWant: a workshop that bought the one unit it wants refuses another seller's
// post of it until its next publish asks again, and posts no want of it meanwhile; a want of two
// units takes a second purchase (#1667).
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
		return r.m.BuysItem(v.Handovers()[i])
	}
	r.m.DemandTick(at(time.Second))
	if !buys() || units() != 1 {
		t.Fatalf("after the publish: the board wants %d, want one unit claimed", units())
	}
	r.m.ItemBought(skinTpl, at(2*time.Second))
	if buys() || units() != 0 {
		t.Fatalf("after the purchase: the board wants %d, want none and no second claim", units())
	}
	r.m.DemandTick(at(6 * time.Second))
	if buys() || units() != 0 {
		t.Fatalf("before the publish is due: the board wants %d, want none", units())
	}
	r.m.DemandTick(at(11 * time.Second))
	if !buys() || units() != 1 {
		t.Fatalf("at the next publish: the board wants %d, want the shortfall asked again", units())
	}
	// The unit filled the shortfall: the next publish asks for nothing.
	r.m.ItemBought(skinTpl, at(12*time.Second))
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
	r.m.ItemBought(skinTpl, at(time.Minute))
	if !buys() || units() != 1 {
		t.Fatalf("after one of two: the board wants %d, want one left", units())
	}
}
