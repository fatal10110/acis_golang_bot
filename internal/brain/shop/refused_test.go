package shop

import (
	"bytes"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
)

// TestBuyRowsRoom checks a purchase stays within the weight and slot limits the
// server refuses a whole buy at, and that a want with no room makes no visit due.
func TestBuyRowsRoom(t *testing.T) {
	const potionWeight = 4 // alacrity's
	wants := []needs.Want{
		want(needs.TierWorkshop, alacrity, 10),
		want(needs.TierWorkshop, shirt, 1),
		want(needs.TierWorkshop, pants, 1),
		want(needs.TierWorkshop, lesser, 3),
	}
	// A Whole want is bought in full or not at all.
	whole := func(item, count int32) []needs.Want {
		w := want(needs.TierWorkshop, item, count)
		w.Whole = true
		return []needs.Want{w}
	}
	items := []botwire.ShopItem{sells(alacrity, 100), sells(shirt, 2430), sells(pants, 4970), sells(lesser, 20)}
	for _, tt := range []struct {
		name                     string
		load, maxLoad, slotLimit int32
		carried                  []botclient.Item
		wants                    []needs.Want // nil: the four above
		rows                     []botwire.BuyRow
		due                      []int32
	}{
		{name: "no limit heard", rows: []botwire.BuyRow{row(alacrity, 10), row(shirt, 1), row(pants, 1), row(lesser, 3)}, due: []int32{alacrity, shirt, pants, lesser}},
		{name: "the weight left", load: 100 - 6*potionWeight - 1, maxLoad: 100, rows: []botwire.BuyRow{row(alacrity, 6), row(shirt, 1), row(pants, 1), row(lesser, 3)}, due: []int32{alacrity, shirt, pants, lesser}},
		{name: "no weight for one", load: 97, maxLoad: 100, rows: []botwire.BuyRow{row(shirt, 1), row(pants, 1), row(lesser, 3)}, due: []int32{shirt, pants, lesser}},
		// The bag holds the adena: two slots more take the potion's new stack and one piece.
		{name: "the slots left", slotLimit: 3, rows: []botwire.BuyRow{row(alacrity, 10), row(shirt, 1)}, due: []int32{alacrity, shirt, pants, lesser}},
		{name: "a full bag", slotLimit: 1, rows: nil, due: nil},
		// A piece takes a slot a unit, carried or not.
		{name: "a piece already carried", slotLimit: 2, carried: []botclient.Item{stack(shirt, 1)}, rows: nil, due: nil},
		{name: "a whole row past the slots", slotLimit: 3, wants: whole(shirt, 3), rows: nil, due: nil},
		{name: "a whole row within the slots", slotLimit: 4, wants: whole(shirt, 3), rows: []botwire.BuyRow{row(shirt, 1), row(shirt, 1), row(shirt, 1)}, due: []int32{shirt}},
		{name: "a whole row past the weight", load: 100 - 6*potionWeight - 1, maxLoad: 100, wants: whole(alacrity, 10), rows: nil, due: nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.bag(append([]botclient.Item{adena(100000)}, tt.carried...)...)
			if tt.wants == nil {
				tt.wants = wants
			}
			r.provider("workshop", 1, tt.wants...)
			r.w.Self.Load, r.w.Self.MaxLoad, r.w.Self.InvLimit = tt.load, tt.maxLoad, tt.slotLimit
			if got := r.s.BuyRows(window(100000, items...)); !slices.Equal(got, tt.rows) {
				t.Errorf("BuyRows = %v, want %v", got, tt.rows)
			}
			// The supplies of the rig's persona (two Escapes) come first.
			got := ids(r.s.DueWants(false))
			got = slices.DeleteFunc(got, func(id int32) bool { return id == soe })
			if !slices.Equal(got, tt.due) {
				t.Errorf("DueWants = %v, want %v", got, tt.due)
			}
		})
	}
}

// TestRefusedHold checks the holds of refused buys: a message refuses only the
// buy waited for, the refused items are left out of the wants until the hold
// ends, each refusal in a row holds twice as long up to refusedMax, and a buy
// the server answers ends the hold.
func TestRefusedHold(t *testing.T) {
	r := newRig(t, nil)
	r.bag(adena(100000))
	var log bytes.Buffer
	gaveUp := r.visiting()
	r.s.d.Log = slog.New(slog.NewTextHandler(&log, nil))
	r.inSight()
	wanted := func(now time.Time) bool {
		r.s.at = now
		return slices.ContainsFunc(r.s.ShopWants(true), func(x botwire.BuyRow) bool { return x.Item == soe })
	}
	buying := func() {
		r.s.nextAt = time.Time{}
		r.s.vis = visit{}
		if !r.s.start(t0) {
			t.Fatal("no visit")
		}
		r.s.vis.step, r.s.vis.buy, r.s.vis.listID = stepBuying, []botwire.BuyRow{row(soe, 1), row(soe, 1)}, 1
	}
	now := t0
	for _, hold := range []time.Duration{retryGap, 2 * retryGap, 4 * retryGap, 8 * retryGap, refusedMax, refusedMax} {
		r.s.at = now
		buying()
		r.s.Refused(130, now)
		if r.s.vis.step != stepBuying {
			t.Fatal("another system message ended the buy")
		}
		r.s.Refused(msgWeightLimit, now)
		if r.s.vis.step != stepIdle {
			t.Fatalf("step %d after the refusal, want the wait over", r.s.vis.step)
		}
		if wanted(now.Add(hold-time.Second)) || !wanted(now.Add(hold)) {
			t.Fatalf("the refused item is not held for %s", hold)
		}
		now = now.Add(hold)
	}
	for _, line := range []string{"shop: request refused", "request=buy", "list=1", "items=[736]", "message=422"} {
		if !bytes.Contains(log.Bytes(), []byte(line)) {
			t.Errorf("the log lacks %q: %s", line, log.String())
		}
	}
	if !bytes.Contains(gaveUp.Bytes(), []byte("reason=refused")) {
		t.Errorf("the give-up lacks reason=refused: %s", gaveUp.String())
	}
	// A held item is in no purchase either.
	r.s.at = now
	buying()
	r.s.Refused(msgWeightLimit, now)
	r.provider("workshop", 1, want(needs.TierWorkshop, lesser, 3))
	if got := r.s.BuyRows(window(100000, sells(soe, soePrice), sells(lesser, 20))); !slices.Equal(got, []botwire.BuyRow{row(lesser, 3)}) {
		t.Errorf("BuyRows with the Scroll of Escape held = %v, want the potions alone", got)
	}
	// The server answers a buy: the next refusal holds from the start again.
	r.s.at = now
	buying()
	r.s.Event(botclient.ItemList{})
	if len(r.s.refused) != 0 {
		t.Errorf("held %v after an answered buy", r.s.refused)
	}
	// A message with no buy waited for is none of the shop's.
	r.s.vis.step = stepSelling
	r.s.Refused(msgSlotsFull, now)
	if r.s.vis.step != stepSelling {
		t.Error("a message ended a sale")
	}
}

// TestSaleHold checks a sale the server left unanswered holds the sales as a
// refused buy holds its items.
func TestSaleHold(t *testing.T) {
	r := newRig(t, nil)
	r.bag(adena(100000))
	r.visiting()
	r.inSight()
	now := t0
	for _, hold := range []time.Duration{retryGap, 2 * retryGap} {
		r.s.nextAt, r.s.vis, r.s.at = time.Time{}, visit{}, now
		if !r.s.start(now) {
			t.Fatal("no visit")
		}
		r.s.vis.step = stepSelling
		r.s.failed(now, errand.ReasonUnanswered, 0)
		if !r.s.sale.held(now.Add(hold-time.Second)) || r.s.sale.held(now.Add(hold)) {
			t.Fatalf("the sale is not held for %s", hold)
		}
		now = now.Add(hold)
	}
	// A visit starts for no held sale, and the sale a merchant takes ends the hold.
	r.bag(adena(100000), stack(shirt, 1))
	r.p.Shop.SellAt, r.p.Supply.Escapes = 1, 0
	r.s.sale = hold{}.next(now)
	r.s.nextAt, r.s.vis = time.Time{}, visit{}
	if r.s.start(now) {
		t.Fatal("a visit to sell while the sales are held")
	}
	r.s.vis = visit{step: stepSelling, sale: []botwire.SellRow{{Object: 5000 + shirt, Item: shirt, Count: 1}}}
	r.bag(adena(100000))
	r.s.saleTaken()
	if r.s.sale.held(now) || r.s.sale.fails != 0 {
		t.Errorf("sale hold %+v after a sale was taken", r.s.sale)
	}
}
