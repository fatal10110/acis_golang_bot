package project

import (
	"testing"
	"time"
)

// TestLootWantsAreTheHunt holds #1555's project side: the loot takes what the plan hunts, not the
// grocer's material, and nothing with no plan or off.
func TestLootWantsAreTheHunt(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000))
	if r.pj.LootWants(matB) {
		t.Error("the loot wants an ingredient before the first plan")
	}
	r.tick(at(time.Second))
	for id, want := range map[int32]bool{matB: true, gem: true, matA: false, adenaID: false, 0: false} {
		if got := r.pj.LootWants(id); got != want {
			t.Errorf("LootWants(%d) = %v, want %v", id, got, want)
		}
	}
	var off *Project
	if off.LootWants(matB) {
		t.Error("a nil project wants an item")
	}
	r.pj.hunt = nil
	if r.pj.LootWants(matB) {
		t.Error("a project with no plan wants an item")
	}
}
