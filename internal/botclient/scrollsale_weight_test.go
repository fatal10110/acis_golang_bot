package botclient

import "testing"

// TestScrollWeightShed checks what the overweight recovery, the town visit's sale
// and the weight stash do with a recipe scroll now that it weighs 30 where the
// table had none (#1560): a scroll kept for a sale to a workshop is never the
// stack the shed drops, nor junk, nor stashed, even when it is the heaviest; a
// scroll under the sale grade is junk and, the heaviest, the one the shed drops.
func TestScrollWeightShed(t *testing.T) {
	tests := []struct {
		name      string
		sellGrade int32
		wantShed  int32
		wantJunk  bool
	}{
		{name: "a scroll kept for a sale", sellGrade: 1, wantShed: 60},
		{name: "a scroll under the sale grade", sellGrade: 2, wantShed: saleScrollObj, wantJunk: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := withSale(newPrivateBrain(t, adenaStack(1000), lootStack(saleScrollObj, falchScroll, 1), lootStack(60, junkMat, 1)))
			b.persona.Shop.SellAt = 1
			b.persona.Project.SellGrade = tt.sellGrade
			b.cfg.Travel.weights = map[int32]int32{falchScroll: 30, junkMat: 1}
			it, ok := b.shedItem(t0)
			if !ok || it.ObjectID != tt.wantShed {
				t.Errorf("shed %d, %v; want %d", it.ObjectID, ok, tt.wantShed)
			}
			if _, junk := b.junk()[saleScrollObj]; junk != tt.wantJunk {
				t.Errorf("junk holds the scroll = %v, want %v", junk, tt.wantJunk)
			}
			w := b.worn()
			if got := b.stashes(b.world.Inventory.Items[saleScrollObj], &w); got && !tt.wantJunk {
				t.Error("the weight stash takes a scroll kept for a sale")
			}
		})
	}
}
