package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/clan"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/inspect"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/valuables"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// TestValuablesEntry holds the entry to its form: the Valuables feature at the place valuables with
// the tag valuables; on, the row valuables is supplied, the round is an errand, the Bot's value is
// there and every package that reads the valuables has its hook set; off, none of it.
func TestValuablesEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "valuables" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureValuables || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"valuables"}) {
		t.Fatalf("the table holds %+v for valuables, want the Valuables feature with a wire and the tag valuables", entry)
	}
	places := []string{"orders", "status", "inspect", "loot", "shop", "warehouse", "trade", "clan", "valuables"}
	fs := []botclient.Feature{botclient.FeatureLoot, botclient.FeatureShop, botclient.FeatureWarehouse, botclient.FeatureTrade, botclient.FeatureClanMember, botclient.FeaturePanelOrders}
	on := placesRig(t, places, append(fs, botclient.FeatureValuables)...)
	v := peek[*valuables.Valuables](on.b, "valuables")
	if v == nil || v.Hooks() == nil {
		t.Fatal("the persona names the valuables and the brain holds none")
	}
	if _, ok := on.b.rules.play["valuables"]; !ok {
		t.Error("no row valuables in the play table")
	}
	if !slices.ContainsFunc(on.b.errands, func(e errand.Errand) bool { return e.Name() == "valuables" && e.Town() }) {
		t.Error("the round is no town errand")
	}
	if on.b.cfg.Valuables() == nil {
		t.Error("the brain has no valuables value of the Bot")
	}
	if h := peek[*loot.Loot](on.b, "loot").Hooks(); h == nil || h.Valuable == nil {
		t.Error("loot has no Valuable")
	}
	if h := peek[*shop.Shop](on.b, "shop").Hooks(); h == nil || h.Valuable == nil || h.ValuableFees == nil {
		t.Error("the shop has no Valuable or ValuableFees")
	}
	if h := peek[*warehouse.Warehouse](on.b, "warehouse").Hooks(); h == nil || h.Valuable == nil || h.ValuableFees == nil || h.MarkDeposited == nil {
		t.Error("the warehouse has no Valuable, ValuableFees or MarkDeposited")
	}
	if h := peek[*clan.Clan](on.b, "clan").Hooks(); h == nil || h.Valuable == nil || h.ValuableUnworn == nil {
		t.Error("the clan has no Valuable or ValuableUnworn")
	}
	h := peek[*trade.Trade](on.b, "trade").Hooks()
	if h == nil || h.Valuable == nil || h.ValuableGoods == nil || h.ValuableUnit == nil || h.AgreedDeal == nil || h.RoundSettle == nil || h.InviteSent == nil {
		t.Error("trade lacks a valuables hook")
	}
	if h := peek[*status.Status](on.b, "status").Hooks(); h == nil || h.Ledger == nil {
		t.Error("the status has no Ledger")
	}
	if h := peek[*inspect.Inspect](on.b, "inspect").Hooks(); h == nil || h.Valuables == nil {
		t.Error("inspect has no Valuables")
	}
	if h := peek[*orders.Orders](on.b, "orders").Hooks(); h == nil || h.WhisperHeard == nil {
		t.Error("the orders have no WhisperHeard")
	}

	off := placesRig(t, places, fs...)
	if peek[*valuables.Valuables](off.b, "valuables") != nil {
		t.Error("a brain whose set lacks the valuables holds one")
	}
	if _, ok := off.b.rules.play["valuables"]; ok {
		t.Error("the row valuables is supplied with the feature off")
	}
	if slices.ContainsFunc(off.b.errands, func(e errand.Errand) bool { return e.Name() == "valuables" }) {
		t.Error("the valuables off holds an errand")
	}
	if h := peek[*loot.Loot](off.b, "loot").Hooks(); h == nil || h.Valuable != nil {
		t.Error("loot has Valuable with the valuables off")
	}
	if h := peek[*shop.Shop](off.b, "shop").Hooks(); h == nil || h.Valuable != nil || h.ValuableFees != nil {
		t.Error("the shop has a valuables hook with the valuables off")
	}
	if h := peek[*warehouse.Warehouse](off.b, "warehouse").Hooks(); h == nil || h.Valuable != nil || h.MarkDeposited != nil {
		t.Error("the warehouse has a valuables hook with the valuables off")
	}
	if h := peek[*trade.Trade](off.b, "trade").Hooks(); h == nil || h.Valuable != nil || h.ValuableGoods != nil || h.RoundSettle != nil {
		t.Error("trade has a valuables hook with the valuables off")
	}
	if h := peek[*status.Status](off.b, "status").Hooks(); h == nil || h.Ledger != nil {
		t.Error("the status has a Ledger with the valuables off")
	}
	if h := peek[*orders.Orders](off.b, "orders").Hooks(); h == nil || h.WhisperHeard != nil {
		t.Error("the orders have WhisperHeard with the valuables off")
	}
}
