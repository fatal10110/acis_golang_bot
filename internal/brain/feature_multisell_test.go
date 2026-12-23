package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/inspect"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
)

// TestMultisellEntry holds the entry to its form: the feature Multisell at the place
// multisell with the tag multisell; on, the rows shadow and exchange, the two errands, the
// handlers, the sent hooks and the needs are supplied and the hooks of gear, the shop and
// inspect are set; off, none of it.
func TestMultisellEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "multisell" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureMultisell || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"multisell"}) {
		t.Fatalf("the table holds %+v for multisell, want the Multisell feature with a wire and the tag multisell", entry)
	}
	places := []string{"orders", "inspect", "spots", "status", "trip", "shots", "loot", "shop", "supplytrip", "warehouse", "gear", "multisell"}
	features := []botclient.Feature{
		botclient.FeatureSpots, botclient.FeatureGatekeeperTrip, botclient.FeatureShots, botclient.FeatureLoot, botclient.FeatureShop,
		botclient.FeatureSupplyTrip, botclient.FeatureWarehouse, botclient.FeatureGear,
	}
	handlers := []string{
		"shadowPage", "exchangePage", "shadowList", "exchangeList", "shadowMessage", "exchangeMessage",
		"shadowSeen", "shadowInventory", "exchangeInventory", "shadowWarp", "exchangeWarp",
	}
	on := entryRig(t, places, append(slices.Clone(features), botclient.FeatureMultisell)...)
	if peek[*multisell.Multisell](on.b, "multisell") == nil {
		t.Fatal("the persona names multisell and the brain holds none")
	}
	for _, name := range []string{"shadow", "exchange"} {
		if _, ok := on.b.rules.play[name]; !ok {
			t.Errorf("no row %s is supplied", name)
		}
		if !slices.ContainsFunc(on.b.errands, func(e errand.Errand) bool { return e.Name() == name }) {
			t.Errorf("errands %v, want %s among them", on.b.errands, name)
		}
		h, ok := on.b.sends.hooks[name+"Sent"]
		if !ok || len(h.kinds) != 4 {
			t.Errorf("the sent hook %sSent is %+v, want the select, talk, bypass and choose", name, h)
		}
	}
	for _, name := range handlers {
		if _, ok := on.b.lists.handlers[name]; !ok {
			t.Errorf("no handler %s", name)
		}
	}
	if h := peek[*gear.Gear](on.b, "gear").Hooks(); h.KeptOverShadow == nil || h.ShadowToWear == nil || h.MerchantGoal == nil || h.MultisellTown == nil ||
		h.ExchangeOffer == nil || h.ViaExchange == nil || h.ExchangeRefused == nil {
		t.Error("a gear hook of the multisell is not set")
	}
	if h := peek[*shop.Shop](on.b, "shop").Hooks(); h.ShadowNext == nil || h.ExchangeKeeps == nil || h.MerchantGoal == nil {
		t.Error("a shop hook of the multisell is not set")
	}
	if h := peek[*inspect.Inspect](on.b, "inspect").Hooks(); h.Shadow == nil {
		t.Error("inspect's Shadow is not the multisell's")
	}

	off := entryRig(t, places, features...)
	if peek[*multisell.Multisell](off.b, "multisell") != nil {
		t.Error("a brain whose set lacks multisell holds one")
	}
	for _, name := range []string{"shadow", "exchange"} {
		if _, ok := off.b.rules.play[name]; ok {
			t.Errorf("the row %s is supplied with the feature off", name)
		}
		if slices.ContainsFunc(off.b.errands, func(e errand.Errand) bool { return e.Name() == name }) {
			t.Errorf("the errand %s is held with the feature off", name)
		}
		if _, ok := off.b.sends.hooks[name+"Sent"]; ok {
			t.Errorf("the sent hook %sSent is supplied with the feature off", name)
		}
	}
	for _, name := range handlers {
		if _, ok := off.b.lists.handlers[name]; ok {
			t.Errorf("the handler %s is supplied with the feature off", name)
		}
	}
	if h := peek[*gear.Gear](off.b, "gear").Hooks(); h.KeptOverShadow != nil || h.ShadowToWear != nil || h.MerchantGoal != nil || h.MultisellTown != nil ||
		h.ExchangeOffer != nil || h.ViaExchange != nil || h.ExchangeRefused != nil {
		t.Error("a gear hook is set with the feature off")
	}
	if h := peek[*shop.Shop](off.b, "shop").Hooks(); h.ShadowNext != nil || h.ExchangeKeeps != nil || h.MerchantGoal != nil {
		t.Error("a shop hook is set with the feature off")
	}
	if peek[*inspect.Inspect](off.b, "inspect").Hooks().Shadow != nil {
		t.Error("inspect's Shadow is set with the feature off")
	}
}

// TestMultisellNeeds holds the exchange's register: the provider is multisell's, with the
// layer below gear's, so that the gear tier reads the exchange's wants, then gear's, then
// the dyes' (today's order, docs/new-brain/shop.md). A nil multisell wants nothing.
func TestMultisellNeeds(t *testing.T) {
	p := multisellNeeds(nil)
	if p.Feature != "multisell" || p.Layer != slices.Index(layerOrder, "gear")-1 || p.Wants == nil {
		t.Fatalf("the provider is %+v, want the feature multisell one layer below gear's with wants", p)
	}
	if got := p.Wants(); len(got) != 0 {
		t.Errorf("a nil multisell wants %v", got)
	}
	want := func(item int32) func() []needs.Want {
		return func() []needs.Want { return []needs.Want{{Row: needs.Row{Item: item, Count: 1}, Tier: needs.TierGear}} }
	}
	b := newTableBrain(t, botclient.Persona{})
	g := gearNeeds(nil)
	g.Wants, p.Wants = want(2), want(1)
	b.needsAdd("dyes", needs.Provider{Wants: want(3)})
	b.needsList().Add(g)
	b.needsList().Add(p)
	var ids []int32
	for _, w := range b.needsList().Wants() {
		ids = append(ids, w.Item)
	}
	if !slices.Equal(ids, []int32{1, 2, 3}) {
		t.Errorf("wants %v, want the exchange, the gear, then the dyes", ids)
	}
}
