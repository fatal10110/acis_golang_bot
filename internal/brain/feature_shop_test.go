package brain

import (
	"reflect"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/deathpenalty"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/inspect"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
)

// TestShopEntry holds the entry to its form: the feature Shop at the place shop
// with the tag shop; on, the row "shop", the errand, the handler, the warp
// handler and the sent hook are supplied and the hooks of loot, the death
// penalty, shots and inspect are set; off, none of it.
func TestShopEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "shop" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureShop || entry.wire == nil || !slices.Equal(entry.tags, []string{"shop"}) {
		t.Fatalf("the table holds %+v for shop, want the Shop feature with a wire and the tag shop", entry)
	}
	places := []string{"inspect", "usemeter", "shots", "loot", "deathpenalty", "shop"}
	on := entryRig(t, places, botclient.FeatureShots, botclient.FeatureLoot, botclient.FeatureDeathPenalty, botclient.FeatureShop)
	s := peek[*shop.Shop](on.b, "shop")
	if s == nil {
		t.Fatal("the persona names shop and the brain holds none")
	}
	if _, ok := on.b.rules.play["shop"]; !ok {
		t.Error("no row shop is supplied")
	}
	if len(on.b.errands) != 1 || on.b.errands[0].Name() != shop.ErrandName {
		t.Errorf("errands %v, want the shop's", on.b.errands)
	}
	for _, name := range []string{"shop", "shopWarp"} {
		if _, ok := on.b.lists.handlers[name]; !ok {
			t.Errorf("no handler %s", name)
		}
	}
	if _, ok := on.b.sends.hooks["shopSent"]; !ok {
		t.Error("no sent hook shopSent")
	}
	if h := peek[*loot.Loot](on.b, "loot").Hooks(); h == nil || h.Keeps == nil {
		t.Error("loot's Keeps is not the shop's")
	}
	if h := peek[*deathpenalty.Deathpenalty](on.b, "deathpenalty").Hooks(); h == nil || h.Floor == nil {
		t.Error("the death penalty's Floor is not the shop's")
	}
	if h := peek[*inspect.Inspect](on.b, "inspect").Hooks(); h == nil || h.Shop == nil || h.Shop() {
		t.Error("inspect's Shop is not the visit's, or a visit is under way with none")
	}
	if h := peek[*shots.Shots](on.b, "shots").Hooks(); h == nil || h.NextWeapon == nil {
		t.Error("shots' NextWeapon is not the shop's")
	}
	// A book that arrived is the derived event: the handler emits it, with no
	// handler of training's yet, without a panic.
	s.WantBook(5000)
	on.b.world.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 9, TemplateID: 5000, Count: 1}}}, t0)
	on.b.lists.handlers["shop"].fn(botclient.ItemList{}, t0)
	if _, ok := on.b.lists.derived[reflect.TypeOf(facts.BookBought{})]; !ok {
		t.Error("the derived event BookBought has no list")
	}

	off := entryRig(t, places, botclient.FeatureLoot, botclient.FeatureDeathPenalty)
	if peek[*shop.Shop](off.b, "shop") != nil {
		t.Error("a brain whose set lacks shop holds one")
	}
	if _, ok := off.b.rules.play["shop"]; ok {
		t.Error("the row shop is supplied with the feature off")
	}
	if len(off.b.errands) != 0 {
		t.Error("an errand is held with the feature off")
	}
	if h := peek[*loot.Loot](off.b, "loot").Hooks(); h != nil && h.Keeps != nil {
		t.Error("loot's Keeps is set with the shop off")
	}
}
