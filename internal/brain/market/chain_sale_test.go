package market

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// wantOf is a workshop's want of one item at price.
func wantOf(item int32, price int64) botclient.WantPiece {
	var w botclient.WantPiece
	w.SetItem(item)
	w.SetUnits(1)
	w.SetPrice(price)
	return w
}

// TestSaleScrollIntermediate holds the scroll sale of an ungraded intermediate's scroll (#1580):
// scrollTop teaches a recipe whose product has no grade, so SellGrade keeps it from a sale, until
// a workshop wants it on the board and the demand tick has seen the want: then the market keeps it
// (Keeps, also while saleItems asks), the warehouse's SaleScroll agrees and the scroll has a sale
// route, so a hunter takes the want and a looted scroll is no junk. A gear scroll keeps its grade
// rule: a workshop's want makes it no sale scroll.
func TestSaleScrollIntermediate(t *testing.T) {
	tests := []struct {
		name  string
		edit  func(r *rig)
		wants map[int32][]botclient.WantPiece // by workshop
		want  bool
	}{
		{name: "wanted by a workshop", wants: map[int32][]botclient.WantPiece{other: {wantOf(scrollTop, 1500)}}, want: true},
		{name: "wanted by no one"},
		{name: "wanted by the bot itself", wants: map[int32][]botclient.WantPiece{selfID: {wantOf(scrollTop, 1500)}}},
		{name: "a want of another item", wants: map[int32][]botclient.WantPiece{other: {wantOf(skinTpl, 1500)}}},
		{
			name: "no reference price", edit: func(r *rig) { delete(r.tm.Prices(), scrollTop) },
			wants: map[int32][]botclient.WantPiece{other: {wantOf(scrollTop, 1500)}},
		},
		{
			name: "a gear product under SellGrade", edit: func(r *rig) { r.tm.Grades()[shirt] = gradeC; r.p.Project.SellGrade = gradeC + 1 },
			wants: map[int32][]botclient.WantPiece{other: {wantOf(scrollTop, 1500)}},
		},
		{
			name: "an ungraded weapon or armor", edit: func(r *rig) { r.tm.Equipment()[shirt] = true },
			wants: map[int32][]botclient.WantPiece{other: {wantOf(scrollTop, 1500)}},
		},
		{
			name: "the option off", edit: func(r *rig) { r.p.Project.SellScrolls = false },
			wants: map[int32][]botclient.WantPiece{other: {wantOf(scrollTop, 1500)}},
		},
		{
			name: "a workshop", edit: func(r *rig) { r.p.Workshop.TownMax = time.Hour },
			wants: map[int32][]botclient.WantPiece{other: {wantOf(scrollTop, 1500)}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, reg := scrollRig(t, adena(5000))
			delete(r.tm.Grades(), shirt)
			delete(r.tm.Equipment(), shirt)
			if tt.edit != nil {
				tt.edit(r)
			}
			for owner, ws := range tt.wants {
				reg.SetWants(owner, ws)
			}
			if r.m.SaleScroll(scrollTop) || r.m.Keeps(scrollTop) {
				t.Fatalf("scroll %d kept before the demand tick saw a want", scrollTop)
			}
			r.m.DemandTick(at(time.Second))
			if got := r.m.SaleScroll(scrollTop); got != tt.want {
				t.Fatalf("SaleScroll = %v, want %v", got, tt.want)
			}
			if got := r.m.Keeps(scrollTop); got != tt.want {
				t.Errorf("Keeps = %v, want %v", got, tt.want)
			}
			r.m.ownKeeps = true
			if got := r.m.Keeps(scrollTop); got != tt.want {
				t.Errorf("Keeps while saleItems asks = %v, want %v", got, tt.want)
			}
			if got := r.m.demandRoute(scrollTop); got != tt.want {
				t.Errorf("demandRoute = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestSaleScrollIntermediateHunted: the seller hunts the intermediate's scroll at the want's price
// while a workshop posts it, keeps it once looted, and lets it go to the junk sale when the want
// is withdrawn (the next demand tick).
func TestSaleScrollIntermediateHunted(t *testing.T) {
	r, reg := scrollRig(t, adena(5000))
	delete(r.tm.Grades(), shirt)
	delete(r.tm.Equipment(), shirt)
	if got := r.m.DemandWants(at(time.Second)); got[scrollTop] != 0 {
		t.Fatalf("wants %v before a workshop posts the scroll", got)
	}
	reg.SetWants(other, []botclient.WantPiece{wantOf(scrollTop, 1500)})
	r.m.DemandTick(at(time.Second))
	if got := r.m.DemandWants(at(time.Second)); got[scrollTop] != 1500 {
		t.Fatalf("wants %v, want the scroll at the workshop's 1500", got)
	}
	if !r.m.LootWants(scrollTop) {
		t.Error("the loot does not take the wanted scroll first")
	}
	reg.SetWants(other, nil)
	r.m.DemandTick(at(time.Second + demandCheck))
	if r.m.Keeps(scrollTop) || r.m.SaleScroll(scrollTop) {
		t.Error("the scroll is kept after the want is withdrawn")
	}
	if got := r.m.DemandWants(at(2 * time.Second)); got[scrollTop] != 0 {
		t.Errorf("wants %v after the withdrawal", got)
	}
}

// TestChainScrollWantStale: a workshop that learned the scroll's recipe after the plan that asked
// for it posts the want no more, though the plan (which only the market rule renews) still holds
// it and the scroll is no longer carried (#1580).
func TestChainScrollWantStale(t *testing.T) {
	r := shippedBootsRig(t)
	r.m.planWorkshopWants(t0)
	posts := func() bool {
		for _, w := range r.m.wantPieces() {
			if w.Item() == leatherScroll {
				return true
			}
		}
		return false
	}
	if !posts() {
		t.Fatalf("scroll %d not posted after the plan", leatherScroll)
	}
	r.w.Recipes.Dwarven = append(r.w.Recipes.Dwarven, leatherRcp)
	if posts() {
		t.Fatalf("scroll %d posted with its recipe %d in the book", leatherScroll, leatherRcp)
	}
}
