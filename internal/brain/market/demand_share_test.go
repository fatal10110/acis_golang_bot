package market

import (
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// shareScroll is the one recipe scroll of shareRig's datapack, a stack as the others are.
const shareScroll int32 = 9301

// shareItems are the items of a random board: stacks, armor and the recipe scroll.
var shareItems = []int32{lesser, greater, skinTpl, thread, legs, shirt, shareScroll}

// shareRig is a rig with a recipe scroll among its items, on an empty board.
func shareRig(t *testing.T) (*rig, *botclient.StoreRegistry) {
	t.Helper()
	dp := datapackOf()
	dp.Recipes[901] = datapack.Recipe{ID: 901, ScrollID: shareScroll, Product: datapack.Ingredient{ItemID: shirt, Count: 1}}
	dp.Stackable[shareScroll] = true
	r := newRigDP(t, dp, nil)
	reg := botclient.NewStoreRegistry([]Point{{}}, r.tm, 5, 150)
	r.cfg.Market = reg
	return r, reg
}

// scanTotals is the reference of huntTotals: what a bot worked out for itself over every want of
// the board v for the drive's board.
func scanTotals(m *Market, v *botclient.MarketView, board *botclient.DriveBoard) []huntTotal {
	self, more := m.d.World.Self.ObjectID, make(map[int32]int32)
	for _, w := range v.Wants() {
		if m.countable(w.Item()) && !board.HasPart(w.Item()) {
			more[w.Item()] += w.Units() - 1
		}
	}
	var out []huntTotal
	for item, t := range v.HuntTotals() {
		out = append(out, huntTotal{item: item, price: t.Price(), open: !slices.Contains(t.Found(), self) && t.RoomLess(self, more[item])})
	}
	return out
}

func byItem(totals []huntTotal) map[int32]huntTotal {
	out := make(map[int32]huntTotal)
	for _, t := range totals {
		out[t.item] = t
	}
	return out
}

// TestHuntTotalsAsBefore (#1733): over random boards, with the bot among the claimers or not and a
// drive part or not, a bot's hunt totals and the price it keeps an item for are what it worked out
// over the whole board itself; the drive's board is read when the totals are worked out and kept
// until the market board moves.
func TestHuntTotalsAsBefore(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 8))
	item := func() int32 { return shareItems[rng.IntN(len(shareItems))] }
	var open, shut, lessMatters int
	for range 300 {
		r, reg := shareRig(t)
		for w := range int32(rng.IntN(4)) {
			wants := make([]botclient.WantPiece, 1+rng.IntN(5))
			for i := range wants {
				wants[i].SetItem(item())
				wants[i].SetUnits(1 + rng.Int32N(5))
				wants[i].SetPrice(1 + rng.Int64N(900))
			}
			reg.SetWants(1+w, wants)
		}
		for c := range int32(rng.IntN(3)) {
			var d botclient.DemandPiece
			d.SetItem(item())
			d.SetUnits(1)
			d.SetPays(rng.Int64N(2) * 500)
			reg.SetDemand(50+c, []botclient.DemandPiece{d})
		}
		for range rng.IntN(16) {
			bot := 200 + rng.Int32N(8)
			if rng.IntN(5) == 0 {
				bot = selfID
			}
			reg.ClaimWant(bot, item(), rng.IntN(3) == 0, time.Hour, t0)
		}
		var board *botclient.DriveBoard
		if rng.IntN(2) == 0 {
			board = &botclient.DriveBoard{Parts: []int32{item(), item()}}
		}
		reg.SetDrive(board)

		v := r.m.readBoard(t0)
		want := byItem(scanTotals(r.m, v, board))
		got := r.m.huntTotals(t0)
		if len(got) != len(want) || !maps.Equal(byItem(got), want) {
			t.Fatalf("totals %+v, want %+v", got, want)
		}
		for _, x := range got {
			if x.open {
				open++
			} else {
				shut++
			}
		}
		if other := byItem(scanTotals(r.m, v, &botclient.DriveBoard{Parts: shareItems})); !maps.Equal(other, want) {
			lessMatters++
		}
		// The drive's board changes and the market board stands: the same answer still.
		reg.SetDrive(&botclient.DriveBoard{Parts: shareItems})
		if !maps.Equal(byItem(r.m.huntTotals(t0)), want) {
			t.Fatal("the totals moved without the market board")
		}
	}
	if open < 100 || shut < 100 || lessMatters < 10 {
		t.Fatalf("%d open, %d shut, %d boards the drive's parts change: too little to compare", open, shut, lessMatters)
	}
}

// TestBuyerPriceReadsTotals (#1733): the price an item is kept for is the board's highest for it,
// and the read works the bot's totals out, so the drive's board is the one of that moment.
func TestBuyerPriceReadsTotals(t *testing.T) {
	r, reg := shareRig(t)
	workshops := []botclient.WantPiece{{}, {}}
	for i, price := range []int64{700, 900} {
		workshops[i].SetItem(skinTpl)
		workshops[i].SetUnits(4)
		workshops[i].SetPrice(price)
		reg.SetWants(1+int32(i), workshops[i:i+1])
	}
	// Three hunt it: room among eight units, none once each workshop's want is one unit.
	for bot := range int32(4) {
		reg.ClaimWant(200+bot, skinTpl, false, time.Hour, t0)
	}
	ledger := reg.Ledger().HuntWorth(skinTpl)
	if ledger != 0 {
		t.Fatalf("the ledger prices the item itself: %d", ledger)
	}
	want := int64(0)
	if r.m.demandRoute(skinTpl) && !r.m.demands(skinTpl) {
		want = 900
	}
	if want == 0 {
		t.Fatal("the rig has no sale route for the item")
	}
	if got := r.m.buyerPrice(skinTpl, t0); got != want {
		t.Errorf("kept for %d, want %d", got, want)
	}
	if got := r.m.buyerPrice(thread, t0); got != 0 {
		t.Errorf("an item nobody wants kept for %d", got)
	}
	// The totals were worked out at the price's read, with no drive: a part now changes nothing
	// until the board moves.
	before := byItem(scanTotals(r.m, r.m.readBoard(t0), nil))[skinTpl]
	reg.SetDrive(&botclient.DriveBoard{Parts: []int32{skinTpl}})
	after := byItem(scanTotals(r.m, r.m.readBoard(t0), reg.Drive()))[skinTpl]
	if before == after {
		t.Fatalf("the part makes no difference: %+v", before)
	}
	if got := byItem(r.m.huntTotals(t0))[skinTpl]; got != before {
		t.Errorf("totals %+v, want those of the price's read, %+v", got, before)
	}
}
