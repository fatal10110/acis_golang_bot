package brain

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/deathpenalty"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/inspect"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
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
	// A book that arrived is the derived event: the handler emits it once, and the
	// next item list, with the book held, none. Training's handler is not written
	// yet, so the test registers one under its name and resolves the lists again.
	var books int
	on.b.lists.add("booksBought", eventHandler{fn: func(any, time.Time) { books++ }, reads: map[reflect.Type]struct{}{reflect.TypeOf(facts.BookBought{}): {}}})
	on.b.lists.resolve(eventKinds, derivedKinds)
	s.WantBook(5000)
	on.b.world.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 9, TemplateID: 5000, Count: 1}}}, t0)
	for _, want := range []int{1, 1} {
		on.b.lists.handlers["shop"].fn(botclient.ItemList{}, t0)
		if books != want {
			t.Fatalf("BookBought emitted %d times, want %d", books, want)
		}
	}
	// The sent hook declares the select too: a click on the merchant counts.
	if h := on.b.sends.hooks["shopSent"]; !slices.Contains(h.kinds, botclient.ActSelect) {
		t.Errorf("the sent hook reads %v, want the select among them", h.kinds)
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

// TestShopVisitOnTheWarp holds what the entry makes of the bot's own warp and of
// a click sent: with a visit under way to the merchant in sight, a sent select
// counts a click, a correction in place (OwnWarp.Fast) keeps the visit and a
// loading-screen teleport drops it.
func TestShopVisitOnTheWarp(t *testing.T) {
	const merchant, grocer = int32(30001), int32(0x20000001)
	var cfg botclient.BrainConfig
	cfg.Persona = botclient.DefaultPersona()
	for _, f := range []botclient.Feature{botclient.FeatureShots, botclient.FeatureLoot, botclient.FeatureDeathPenalty, botclient.FeatureShop} {
		cfg.Persona.Features |= 1 << f
	}
	cfg.Persona.Supply = botclient.SupplyPolicy{Refill: 25, Escapes: 2}
	cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Spawns: []datapack.Spawn{{NPCID: merchant, Positions: []datapack.Position{{X: 1000}}}}}}},
		NPCs:      map[int32]datapack.NPC{merchant: {Type: "Merchant"}},
		BuyLists:  []datapack.BuyList{{ID: 1, NPCID: merchant, Products: []datapack.Product{{ItemID: 1060, Price: 20}}}},
	}, botclient.DefaultSupplyConfig())
	var table []featureEntry
	for _, e := range features() {
		if slices.Contains([]string{"inspect", "usemeter", "shots", "loot", "deathpenalty", "shop"}, e.place) {
			table = append(table, e)
		}
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 1, TemplateID: 57, Count: 100000}}}, t0)
	w.Apply(botclient.NPCInfo{ObjectID: grocer, NPCID: merchant, Pos: botclient.Point{X: 100}}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	s := peek[*shop.Shop](r.b, "shop")
	r.b.needsList().Add(needs.Provider{Feature: "test", Wants: func() []needs.Want {
		return []needs.Want{{Row: needs.Row{Item: 1060, Count: 20}, Tier: needs.TierSupplies}}
	}})
	start := func() botclient.Action {
		t.Helper()
		a, ok := s.Rule(t0)
		if !ok || a.Kind() != botclient.ActSelect || !s.Active() {
			t.Fatalf("no visit to the merchant in sight: %v %v", a.Kind(), ok)
		}
		return a
	}
	clicks := func() int { return r.b.errands[0].Visits()[0].Clicks() }

	sel := start()
	if clicks() != 0 {
		t.Fatalf("clicks %d before any frame went out", clicks())
	}
	r.b.sends.hooks["shopSent"].run(sel, t0)
	if clicks() != 1 {
		t.Errorf("a sent select counted %d clicks, want 1", clicks())
	}
	warp := r.b.lists.handlers["shopWarp"].fn
	warp(facts.OwnWarp{Fast: true}, t0)
	if !s.Active() {
		t.Error("a correction in place dropped the visit")
	}
	warp(facts.OwnWarp{}, t0)
	if s.Active() {
		t.Error("a loading-screen teleport kept the visit")
	}
}
