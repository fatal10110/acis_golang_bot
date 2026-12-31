package market

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
)

// weighs gives r's market the real gear package's load test (Gear.LoadFits), over a max load of
// 1000, with skins and threads weighing as given.
func weighs(r *rig, skin, threads int32) {
	r.m.d.Gear = gear.New(gear.Deps{World: r.w, Persona: r.p, Cfg: r.cfg})
	r.tm.Weights()[skinTpl], r.tm.Weights()[thread] = skin, threads
	r.w.Self.MaxLoad = 1000
}

// TestWantsPastLoad holds the mark on a workshop's wants (#1719): an item not one unit of which
// fits under the half-speed band is marked full, the want staying on the board, and unmarked at
// the next publish after the load has room; the log says when the first is marked and when none is.
func TestWantsPastLoad(t *testing.T) {
	tests := []struct {
		name         string
		skin, thread int32
		load         int32
		full         []int32
	}{
		{name: "room for both", skin: 100, thread: 10},
		{name: "no room for the heavy one", skin: 700, thread: 10, full: []int32{skinTpl}},
		{name: "a slowed workshop takes neither", skin: 100, thread: 10, load: 700, full: []int32{skinTpl, thread}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, reg := scrollRig(t, adena(100000))
			r.p.Workshop.TownMax = time.Hour
			r.m.d.Hooks.HuntShortfall = func() map[int32]bool { return map[int32]bool{skinTpl: true, thread: true} }
			weighs(r, tt.skin, tt.thread)
			r.w.Self.Load = tt.load
			full := func(now time.Time) (got []int32) {
				r.m.publishWants(now)
				v, _ := reg.Snapshot(0, now)
				if len(v.Wants()) != 2 {
					t.Fatalf("wants %+v, want both on the board", v.Wants())
				}
				for _, w := range v.Wants() {
					if w.Full() {
						got = append(got, w.Item())
					}
				}
				return got
			}
			if got := full(t0); !slices.Equal(got, tt.full) {
				t.Fatalf("marked %v, want %v", got, tt.full)
			}
			r.w.Self.Load, r.w.Self.MaxLoad = 0, 10000
			if got := full(at(demandGap)); got != nil {
				t.Fatalf("marked %v once unloaded, want none", got)
			}
			want := 0
			if tt.full != nil {
				want = 2
			}
			if got := strings.Count(r.log.String(), "demand: wants past the load"); got != want {
				t.Fatalf("%d log lines, want %d", got, want)
			}
		})
	}
}

// TestSalePastLoad holds what a seller does with a marked want (#1719): no offer names its
// owner and a standing post for it alone no longer stands, while the deposit, the keep and the
// hunt read it as before.
func TestSalePastLoad(t *testing.T) {
	const other = visitShop + 1
	tests := []struct {
		name            string
		full, otherFull bool
		otherPrice      int64
		buyers          []int32
		price           int64
	}{
		{name: "both have room", otherPrice: 100, buyers: []int32{visitShop, other}, price: 100},
		{name: "one is full", full: true, otherPrice: 100, buyers: []int32{other}, price: 100},
		{name: "the dearer one is full", full: true, otherPrice: 90, buyers: []int32{other}, price: 90},
		{name: "both are full", full: true, otherFull: true, otherPrice: 100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, reg := storedRig(t, 0, 0, botclient.Item{ObjectID: holdObj, TemplateID: skinTpl, Count: 4})
			l := workshopListing(other, 0)
			l.SetName("other")
			h.publishAt(l, 500)
			set := func(owner int32, price int64, full bool) {
				w := wantPiece(skinTpl, 6, price)
				w.SetFull(full)
				reg.SetWants(owner, []botclient.WantPiece{w})
			}
			set(visitShop, 100, tt.full)
			set(other, tt.otherPrice, tt.otherFull)
			buyers, got := h.m.itemBuyers(skinTpl, 0, t0)
			if !slices.Equal(buyers, tt.buyers) || got != tt.price {
				t.Fatalf("buyers %v at %d, want %v at %d", buyers, got, tt.buyers, tt.price)
			}
			id := reg.PostItemSaleUnits(holder, skinTpl, 0, []int32{visitShop}, 100, 4, time.Minute, t0)
			if got := h.m.ItemSaleStands(handover(t, reg, id, t0), t0); got != !tt.full {
				t.Fatalf("the post stands: %v, want %v", got, !tt.full)
			}
			if !h.m.WantedForSale(skinTpl, t0) {
				t.Fatal("the deposit takes the wanted material")
			}
			h.m.huntTotals(t0)
			if h.m.hunt.totalPrices[skinTpl] != 100 {
				t.Fatalf("hunted at %d, want 100", h.m.hunt.totalPrices[skinTpl])
			}
		})
	}
}
