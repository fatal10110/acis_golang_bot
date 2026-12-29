package trade

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestClaimDearestSaleFirst: a workshop claims the customer sale at the highest price and the
// oldest of a price, so a cheap material's post holds back no crafted one's; every other post
// keeps its place in the board's order (#1667).
func TestClaimDearestSaleFirst(t *testing.T) {
	const third = otherID + 1
	tests := []struct {
		name  string
		posts []int32 // prices of the sales of otherID, otherID+1, ... oldest first
		craft int     // the place of a crafting post among them, -1 for none
		want  int     // the claimed post's place
	}{
		{"the dear one behind the cheap", []int32{100, 500}, -1, 1},
		{"the oldest of a price", []int32{500, 500}, -1, 0},
		{"a crafting post keeps its place", []int32{100, 500}, 0, 0},
		{"a sale ahead of a later crafting post stays ahead", []int32{100, 500}, 2, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, potions())
			r.persona.Workshop.TownMax = 1
			reg := board(r, 60)
			h := r.tr.Hooks()
			h.WorkshopSessions = func() bool { return true }
			h.BuysItem = func(botclient.MarketHandover) bool { return true }
			h.TakesCraft = func([]BuyRow) bool { return true }
			var ids []int
			craft := func() {
				ids = append(ids, reg.PostCraftHandover(third+9, selfID, 0, []BuyRow{{Item: stackTmpl, Count: 1}}, t0))
			}
			for i, price := range tt.posts {
				if tt.craft == i {
					craft()
				}
				ids = append(ids, reg.PostItemSale(otherID+int32(i), skinID, 0, []int32{selfID}, price, botclient.SaleRosterTTL, t0))
			}
			if tt.craft == len(tt.posts) {
				craft()
			}
			r.tr.HandoverHolds(t0)
			if got := r.tr.Hand().Claim; got != ids[tt.want] {
				t.Fatalf("claimed %d, want %d of %v", got, ids[tt.want], ids)
			}
		})
	}
}
