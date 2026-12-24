package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/crafting"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// TestCraftingEntry holds the entry to its form: the Crafting feature at the place crafting with the
// tag crafting; on, the three rows, the handlers, the sent hooks, the errand, the needs provider and
// the hooks of the packages below are supplied; off, none of it but the stop of row craft, which gives
// the board back whatever the persona holds.
func TestCraftingEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "crafting" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureCrafting || entry.always == nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"crafting"}) {
		t.Fatalf("the table holds %+v for crafting, want the Crafting feature with an always part, a wire and the tag crafting", entry)
	}
	places := []string{"orders", "status", "warehouse", "shop", "multisell", "rest", "crafting"}
	on := placesRig(t, places, botclient.FeaturePanelOrders, botclient.FeatureWarehouse, botclient.FeatureShop, botclient.FeatureMultisell, botclient.FeatureCrafting)
	c := peek[*crafting.Crafting](on.b, "crafting")
	if c == nil || c.Hooks() == nil {
		t.Fatal("the persona names crafting and the brain holds none")
	}
	for _, name := range []string{"announce", "recipe", "craft"} {
		if _, ok := on.b.rules.play[name]; !ok {
			t.Errorf("no row %s in the play table", name)
		}
	}
	if _, ok := on.b.rules.stopOnly["craft"]; !ok {
		t.Error("no stop of row craft")
	}
	for _, name := range []string{"recipe", "craft", "crystallize"} {
		if _, ok := on.b.lists.handlers[name]; !ok {
			t.Errorf("no handler %s", name)
		}
	}
	for name, kinds := range map[string]int{"announceSent": 2, "learnSent": 2} {
		if h, ok := on.b.sends.hooks[name]; !ok || len(h.kinds) != kinds {
			t.Errorf("the sent hook %s is %+v, want %d kinds", name, h, kinds)
		}
	}
	if h, ok := on.b.sends.hooks["craftSent"]; !ok || !h.every {
		t.Errorf("the sent hook craftSent is %+v, want every kind", h)
	}
	if !slices.ContainsFunc(on.b.errands, func(e errand.Errand) bool { return e.Name() == "craft" }) {
		t.Error("crafting holds no errand")
	}
	if len(on.b.starts) == 0 {
		t.Error("no start of the session")
	}
	// What the packages below read of it.
	if h := peek[*orders.Orders](on.b, "orders").Hooks(); h == nil || h.CraftOrder == nil || h.HeardCraft == nil || h.HeardClan == nil {
		t.Errorf("orders' hooks %+v, want the craft order's", h)
	}
	if h := peek[*status.Status](on.b, "status").Hooks(); h == nil || h.Crafter == nil {
		t.Error("the status has no crafter")
	}
	if h := peek[*warehouse.Warehouse](on.b, "warehouse").Hooks(); h == nil || h.Crafting == nil || h.CrafterWant == nil {
		t.Error("the warehouse has no Crafting and CrafterWant")
	}
	if h := peek[*shop.Shop](on.b, "shop").Hooks(); h == nil || h.NoteBuy == nil {
		t.Error("the shop has no NoteBuy")
	}
	if h := peek[*multisell.Multisell](on.b, "multisell").Hooks(); h == nil || h.CrystalBatch == nil {
		t.Error("multisell has no CrystalBatch")
	}
	// Crafting off: the stop is the always part's, the rest is absent.
	off := placesRig(t, places, botclient.FeaturePanelOrders, botclient.FeatureWarehouse)
	if peek[*crafting.Crafting](off.b, "crafting") != nil {
		t.Error("a brain whose set lacks crafting holds one")
	}
	if _, ok := off.b.rules.stopOnly["craft"]; !ok {
		t.Error("no stop of row craft with the feature off: a member that is no crafter keeps the board's lease")
	}
	for _, name := range []string{"announce", "recipe", "craft"} {
		if _, ok := off.b.rules.play[name]; ok {
			t.Errorf("the row %s is supplied with the feature off", name)
		}
	}
	for _, name := range []string{"recipe", "craft", "crystallize"} {
		if _, ok := off.b.lists.handlers[name]; ok {
			t.Errorf("the handler %s is supplied with the feature off", name)
		}
	}
	for _, name := range []string{"announceSent", "learnSent", "craftSent"} {
		if _, ok := off.b.sends.hooks[name]; ok {
			t.Errorf("the sent hook %s is supplied with the feature off", name)
		}
	}
	if slices.ContainsFunc(off.b.errands, func(e errand.Errand) bool { return e.Name() == "craft" }) {
		t.Error("crafting off holds an errand")
	}
}

// TestCraftingNeeds holds the order of the workshop tier (docs/new-brain/shop.md, #981): the D-grade
// gear to crystallize comes before the workshop's ore, which the market's layer above crafting's holds.
func TestCraftingNeeds(t *testing.T) {
	p := craftingNeeds(crafting.New(crafting.Deps{}))
	if p.Feature != "crafting" || p.Layer >= slices.Index(layerOrder, "market") || p.Wants == nil {
		t.Errorf("crafting's provider %+v, want the feature crafting on a layer below the market's", p)
	}
	if got := p.Wants(); len(got) != 0 {
		t.Errorf("wants %+v of a crafting with no workshop, want none", got)
	}
}
