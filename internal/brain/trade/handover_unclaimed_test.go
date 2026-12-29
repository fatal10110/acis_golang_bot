package trade

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestSaleUnclaimedTold: the seller tells the market of a customer sale that expired with no
// claim (ItemSaleUnclaimed, #1671), and of no other end: a claimed one, whether its claimer
// let it go or its claim ran out, and one the bot took off the board itself.
func TestSaleUnclaimedTold(t *testing.T) {
	const ttl = 10 * time.Minute
	tests := []struct {
		name string
		run  func(t *testing.T, r *rig, reg *botclient.StoreRegistry, id int)
		told int
	}{
		{name: "expired unclaimed", told: 1, run: func(_ *testing.T, r *rig, _ *botclient.StoreRegistry, _ int) {
			r.tr.HandoverRule(at(time.Second))
			r.tr.HandoverRule(at(ttl))
			r.tr.HandoverRule(at(ttl + time.Second))
		}},
		{name: "claimed and let go", run: func(t *testing.T, r *rig, reg *botclient.StoreRegistry, id int) {
			if !reg.ClaimHandover(id, otherID, 0, t0) {
				t.Fatal("not claimed")
			}
			r.tr.HandoverRule(at(time.Second))
			reg.ReleaseHandover(id, otherID)
			r.tr.HandoverRule(at(2 * time.Second))
		}},
		{name: "claimed and run out", run: func(t *testing.T, r *rig, reg *botclient.StoreRegistry, id int) {
			if !reg.ClaimHandover(id, otherID, 0, t0) {
				t.Fatal("not claimed")
			}
			r.tr.HandoverRule(at(time.Second))
			r.tr.HandoverRule(at(time.Hour))
		}},
		{name: "dropped by the bot", run: func(_ *testing.T, r *rig, _ *botclient.StoreRegistry, _ int) {
			r.tr.DropHandover("no buyer")
			r.tr.HandoverRule(at(ttl))
		}},
		{name: "the one after a claimed one", told: 1, run: func(t *testing.T, r *rig, reg *botclient.StoreRegistry, id int) {
			if !reg.ClaimHandover(id, otherID, 0, t0) {
				t.Fatal("not claimed")
			}
			r.tr.HandoverRule(at(time.Second))
			reg.ReleaseHandover(id, otherID)
			r.tr.HandoverRule(at(2 * time.Second))
			next := reg.PostItemSale(selfID, skinID, 0, []int32{otherID}, salePrice, ttl, at(3*time.Second))
			h := r.tr.Hand()
			h.ID, h.Sale, h.Price, h.Sells = next, skinID, salePrice, true
			r.tr.HandoverRule(at(3*time.Second + ttl))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, botclient.Item{ObjectID: stackObj, TemplateID: skinID, Count: 1, Category: 4, SubCategory: 5})
			reg := board(r, 60)
			told := 0
			r.tr.Hooks().ItemSaleUnclaimed = func(time.Time) { told++ }
			id := reg.PostItemSale(selfID, skinID, 0, []int32{otherID}, salePrice, ttl, t0)
			h := r.tr.Hand()
			h.ID, h.Sale, h.Price, h.Sells = id, skinID, salePrice, true
			tt.run(t, r, reg, id)
			if told != tt.told {
				t.Fatalf("told %d times, want %d", told, tt.told)
			}
		})
	}
}
