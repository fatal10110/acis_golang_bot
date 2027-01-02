package brain

import (
	"maps"
	"math/rand/v2"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The templates of the junk rig: two swords, two bows, their arrows, a shirt,
// soulshots, a potion, the Scroll of Escape, an Antidote, an extra supply and
// loot nobody keeps.
const (
	junkSword     = int32(1)
	junkSword2    = int32(2)
	junkBow       = int32(14)
	junkBow2      = int32(15)
	junkArrow     = int32(17)
	junkShirt     = int32(21)
	junkShot      = int32(1835)
	junkPotion    = int32(1061)
	junkEscape    = int32(736)
	junkAntidote  = int32(1831)
	junkExtra     = int32(3031)
	junkLoot      = int32(5000)
	junkMerchant  = int32(30001)
	junkBagPieces = 24
	// The body part masks of a one-handed weapon and a chest piece.
	junkRHand = int32(0x0080)
	junkChest = int32(0x0400)
)

// junkRig is a brain of a level 45 Hawkeye with the shop, the gear errand, the
// shots, the use meter and the workshop's keep hook wired, over a merchant that
// sells the rig's gear and supplies, and an Extra supply on the persona. more are
// features wired besides.
func junkRig(t testing.TB, more ...botclient.Feature) (*Brain, *shop.Shop) {
	t.Helper()
	return junkRigOn(t, nil, more...)
}

// junkRigOn is junkRig over its datapack as edit changes it, nil for no change.
func junkRigOn(t testing.TB, edit func(*datapack.Datapack), more ...botclient.Feature) (*Brain, *shop.Shop) {
	t.Helper()
	var cfg botclient.BrainConfig
	cfg.Persona = botclient.DefaultPersona()
	cfg.Persona.Features = 0
	for _, f := range append(more,
		botclient.FeatureSpots, botclient.FeatureGatekeeperTrip, botclient.FeatureShots, botclient.FeatureLoot, botclient.FeatureShop,
		botclient.FeatureSupplyTrip, botclient.FeatureWarehouse, botclient.FeatureGear, botclient.FeatureMultisell,
		botclient.FeatureCrafting, botclient.FeatureWorkshop,
	) {
		cfg.Persona.Features |= 1 << f
	}
	cfg.Persona.Workshop = botclient.WorkshopPersona().Workshop
	cfg.Persona.PvP.CureStock = 5
	cfg.Persona.Supply.Extra = func(*botclient.World) map[int32]int32 { return map[int32]int32{junkExtra: 7} }
	products := []datapack.Product{}
	for _, id := range []int32{junkSword, junkSword2, junkBow, junkBow2, junkArrow, junkShirt, junkShot, junkPotion, junkEscape, junkAntidote} {
		products = append(products, datapack.Product{ItemID: id, Price: 100 * id})
	}
	dp := &datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{
			Spawns: []datapack.Spawn{{NPCID: junkMerchant, Positions: []datapack.Position{{X: 1000}}}},
		}}},
		NPCs:     map[int32]datapack.NPC{junkMerchant: {Type: "Merchant"}},
		BuyLists: []datapack.BuyList{{ID: 1, NPCID: junkMerchant, Products: products}},
		Items: map[int32]datapack.Item{
			junkSword:  {ID: junkSword, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 800, Soulshots: 1},
			junkSword2: {ID: junkSword2, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 8000, Soulshots: 1},
			junkBow:    {ID: junkBow, Type: "Weapon", BodyPart: "lrhand", Kind: "BOW", Price: 12500, Soulshots: 1},
			junkBow2:   {ID: junkBow2, Type: "Weapon", BodyPart: "lrhand", Kind: "BOW", Price: 25000, Soulshots: 1},
			junkArrow:  {ID: junkArrow, Type: "EtcItem", BodyPart: "lhand", Kind: "ARROW", Price: 2},
			junkShirt:  {ID: junkShirt, Type: "Armor", BodyPart: "chest", Kind: "LIGHT", Price: 2430},
		},
		EtcItems: map[int32]datapack.EtcItem{junkShot: {Kind: datapack.EtcSoulshot, Weight: 1, Sellable: true}},
		Prices:   map[int32]int32{junkSword: 800, junkSword2: 8000, junkBow: 12500, junkBow2: 25000},
	}
	if edit != nil {
		edit(dp)
	}
	cfg.Travel = botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: self, Name: "Bot", ClassID: 9, Level: 45, Running: true, HP: 100, MaxHP: 100}, t0)
	b := newBrain(w, botclient.NewEvents(8), newRecorder(), newFakeClock(t0), cfg, features())
	b.publishBuild()
	s := peek[*shop.Shop](b, "shop")
	if h := s.Hooks(); h.NextWeapon == nil || h.WearsNext == nil || h.ExchangeKeeps == nil || h.ShadowNext == nil {
		t.Fatal("the rig's shop lacks the gear's and the exchange's hooks")
	}
	return b, s
}

// junkStack is one carried stack of template tpl, at object id obj.
func junkStack(obj, tpl, count int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: tpl, Count: count}
}

// junkWorn is the piece of template tpl worn at body part part.
func junkWorn(obj, tpl, part int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: tpl, Count: 1, Equipped: true, BodySlot: part}
}

// junkByItem is Junk's answer with every item asked on its own, as before the
// pass over the bag: KeepsItem reads the next bow's arrows and the supplies
// afresh for each. No template of the rig is left out by a sell window.
func junkByItem(b *Brain, s *shop.Shop) map[int32]shop.Item {
	h := s.Hooks()
	out := make(map[int32]shop.Item)
	for id, it := range b.world.Inventory.Items {
		if it.Equipped || it.SubCategory == botclient.SubCategoryQuest || it.Augmentation != 0 || s.KeepsItem(it) ||
			h.WearsNext != nil && h.WearsNext(it) || h.FallsBack != nil && h.FallsBack(it) ||
			h.KeepsForSet != nil && h.KeepsForSet(it) || h.Valuable != nil && h.Valuable(it) {
			continue
		}
		out[id] = it
	}
	return out
}

// TestJunkOnePassAnswersAsItemByItem compares Junk, which reads the next bow's
// arrows and the supplies once a pass, with the answer that reads them for each
// item, over random bags of one bot, one after another, so an answer kept from
// the bag before would show.
func TestJunkOnePassAnswersAsItemByItem(t *testing.T) {
	b, s := junkRig(t)
	rng := rand.New(rand.NewPCG(1613, 1))
	templates := []int32{
		junkSword, junkSword2, junkBow, junkBow2, junkArrow, junkShirt, junkShot,
		junkPotion, junkEscape, junkAntidote, junkExtra, junkLoot, junkLoot + 1,
	}
	wornWeapons := []struct{ tpl, part int32 }{
		{}, {junkSword, junkRHand}, {junkSword2, junkRHand}, {junkBow, botclient.PartLRHand},
	}
	kept, sold := map[int32]int{}, map[int32]int{}
	for trial := range 600 {
		b.cfg.Travel.Shadows()[junkSword2] = trial%3 == 0
		bag := []botclient.Item{junkStack(1, 57, rng.Int32N(100000))}
		if w := wornWeapons[rng.IntN(len(wornWeapons))]; w.tpl != 0 {
			bag = append(bag, junkWorn(2, w.tpl, w.part))
		}
		for i := range rng.IntN(12) {
			bag = append(bag, junkStack(100+int32(i), templates[rng.IntN(len(templates))], 1+rng.Int32N(500)))
		}
		b.world.Apply(botclient.ItemList{Items: bag}, t0)
		got, want := s.Junk(), junkByItem(b, s)
		if !maps.Equal(got, want) {
			t.Fatalf("trial %d, bag %v: junk %v, item by item %v", trial, bag, got, want)
		}
		for _, it := range bag {
			if it.Equipped {
				continue
			}
			if _, ok := got[it.ObjectID]; ok {
				sold[it.TemplateID]++
			} else {
				kept[it.TemplateID]++
			}
		}
	}
	// Both answers came up where the pass's reads decide them: the arrows of a
	// carried bow, and the supplies; loot nobody keeps is junk.
	for _, tpl := range []int32{junkArrow, junkBow} {
		if kept[tpl] == 0 || sold[tpl] == 0 {
			t.Errorf("template %d was kept %d and junk %d times, want both", tpl, kept[tpl], sold[tpl])
		}
	}
	if kept[junkExtra] == 0 || sold[junkExtra] != 0 || kept[junkLoot] != 0 || sold[junkLoot] == 0 {
		t.Errorf("the extra supply was junk %d times and the loot kept %d times, want neither", sold[junkExtra], kept[junkLoot])
	}
}

// BenchmarkJunk is one pass over a bag of a bot that wears a shadow sword and
// carries a sword, two bows, supplies and loot.
func BenchmarkJunk(b *testing.B) {
	br, s := junkRig(b)
	br.cfg.Travel.Shadows()[junkSword2] = true
	bag := []botclient.Item{
		junkStack(1, 57, 50000), junkWorn(2, junkSword2, junkRHand), junkWorn(3, junkShirt, junkChest),
		junkStack(4, junkSword, 1), junkStack(5, junkBow, 1), junkStack(6, junkBow2, 1), junkStack(7, junkArrow, 500),
		junkStack(8, junkShot, 900), junkStack(9, junkPotion, 40), junkStack(10, junkEscape, 2),
	}
	for i := range junkBagPieces {
		bag = append(bag, junkStack(100+int32(i), junkLoot+int32(i), 3))
	}
	br.world.Apply(botclient.ItemList{Items: bag}, t0)
	if n := len(s.Junk()); n < junkBagPieces {
		b.Fatalf("junk holds %d stacks, want the %d of loot among them", n, junkBagPieces)
	}
	b.ReportAllocs()
	for b.Loop() {
		s.Junk()
	}
}
