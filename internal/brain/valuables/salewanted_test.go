package valuables

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestSaleWanted is T3: a recipe scroll a workshop wants on the board (project's Wanted) is no valuable,
// carried or stored, whatever its score; the same template, unwanted, stays one.
func TestSaleWanted(t *testing.T) {
	r := newRig(t)
	wanted := map[int32]bool{}
	r.v.Hooks().SaleWanted = func(id int32) bool { return wanted[id] }
	stored := botclient.WarehouseItem{ObjectID: swordObj, TemplateID: sword, Count: 1}
	if !r.v.Valuable(item(swordObj, sword)) || !r.v.ValuableUnworn(item(swordObj, sword)) || !r.v.row(stored) {
		t.Fatal("an unwanted sword is no valuable, carried or stored")
	}
	wanted[sword] = true
	if r.v.Valuable(item(swordObj, sword)) || r.v.ValuableUnworn(item(swordObj, sword)) {
		t.Error("a wanted scroll is a carried valuable")
	}
	if r.v.row(stored) {
		t.Error("a wanted scroll is a stored valuable")
	}
	if !r.v.Valuable(item(wandObj, wand)) {
		t.Error("another valuable is not one while one scroll is wanted")
	}
}
