package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
)

// TestLootEntry holds the entry to its form: the feature Loot at the place
// loot with the tag loot; on, the three rows, the hook "lootSent", the call
// "groundLogTick" and the two hooks the loot sets on combat and on the orders
// are supplied, and the value is read by the layers above through peek; off,
// none of them is.
func TestLootEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "loot" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureLoot || entry.wire == nil || !slices.Equal(entry.tags, []string{"loot"}) {
		t.Fatalf("the table holds %+v for loot, want the Loot feature with a wire and the tag loot", entry)
	}
	places := []string{"combat", "orders", "loot"}
	on := placesRig(t, places, botclient.FeatureCombat, botclient.FeaturePanelOrders, botclient.FeatureLoot)
	if peek[*loot.Loot](on.b, "loot") == nil {
		t.Fatal("the persona names loot and the brain holds none")
	}
	for _, row := range []string{"overweight", "overweight hold", "loot"} {
		if _, ok := on.b.rules.play[row]; !ok {
			t.Errorf("no row %q is supplied", row)
		}
	}
	if _, ok := on.b.sends.hooks["lootSent"]; !ok || !on.b.sends.hooks["lootSent"].every {
		t.Error("the hook lootSent is not supplied for every kind")
	}
	if _, ok := on.b.rules.calls["groundLogTick"]; !ok {
		t.Error("no call groundLogTick is supplied")
	}
	if len(on.b.ends) != 1 {
		t.Errorf("%d end calls, want the loot's session line", len(on.b.ends))
	}
	if h := peek[*combat.Combat](on.b, "combat").Hooks(); h.LootQueued == nil {
		t.Error("combat's LootQueued is not set by the loot")
	}
	if h := peek[*orders.Orders](on.b, "orders").Hooks(); h.StayLeavesMateDrops == nil {
		t.Error("the orders' StayLeavesMateDrops is not set by the loot")
	}

	off := placesRig(t, places, botclient.FeatureCombat, botclient.FeaturePanelOrders)
	if peek[*loot.Loot](off.b, "loot") != nil {
		t.Error("a brain whose set lacks loot holds one")
	}
	for _, row := range []string{"overweight", "overweight hold", "loot"} {
		if _, ok := off.b.rules.play[row]; ok {
			t.Errorf("the row %q is supplied with the feature off", row)
		}
	}
	if _, ok := off.b.sends.hooks["lootSent"]; ok {
		t.Error("the hook lootSent is supplied with the feature off")
	}
	if len(off.b.ends) != 0 {
		t.Errorf("%d end calls with loot off, want none", len(off.b.ends))
	}
	if h := peek[*combat.Combat](off.b, "combat").Hooks(); h.LootQueued != nil {
		t.Error("LootQueued is set with loot off")
	}
	if h := peek[*orders.Orders](off.b, "orders").Hooks(); h.StayLeavesMateDrops != nil {
		t.Error("StayLeavesMateDrops is set with loot off")
	}
}
