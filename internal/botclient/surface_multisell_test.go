package botclient

import (
	"maps"
	"slices"
	"testing"
)

// TestMultisellSurface holds the accessors the new brain's multisell package reads to
// what the travel map indexed: the shadow sword's row of list 319463001 reached by
// merchant 30084 at levels 40 to 45, taking its price in adena alone, and the dual's row
// of list 1001 read as a recipe of gear.
func TestMultisellSurface(t *testing.T) {
	m := ShadowTravel()
	var src MultisellSource
	for _, id := range slices.Sorted(maps.Keys(m.ShadowWeapons())) {
		if s := m.MultisellSources(id); len(s) > 0 {
			src = s[0]
			break
		}
	}
	if src.list == nil {
		t.Fatal("no shadow weapon has a row")
	}
	if src.ListName() != "319463001" || src.ListID() != src.list.id || len(src.ListReach()) != len(src.list.reach) {
		t.Errorf("list %q (%d) reach %v, want the row's list 319463001", src.ListName(), src.ListID(), src.ListReach())
	}
	if price, ok := RowAdena(src.Row()); !ok || price != ShadowPrice {
		t.Errorf("RowAdena = %d, %v, want %d, true", price, ok, ShadowPrice)
	}
	r := src.ListReach()[0]
	if r.NPC() != ShadowMerchantNPC || !r.InBand(ShadowBand) || r.InBand(ShadowBand-100) || len(r.Bypasses()) == 0 {
		t.Errorf("reach %+v, want merchant %d opening the band of %d", r, ShadowMerchantNPC, ShadowBand)
	}
	d := DualTravel()
	if len(d.DualGear()) == 0 {
		t.Fatal("no dual sword indexed")
	}
	row := d.MultisellSources(d.DualGear()[0])[0]
	pieces, crystals, _, ok := ExchangeRow(row.ListName(), row.Row(), d.Gear())
	if !ok || row.ListName() != DualList || len(pieces) != 2 || crystals[0] == 0 {
		t.Errorf("ExchangeRow = %v, %v, %v, want two swords and Crystal D of list %s", pieces, crystals, ok, DualList)
	}
	if got := LuxuryLists(); len(got) != 2 {
		t.Errorf("luxury lists %v, want 2", got)
	}
}
