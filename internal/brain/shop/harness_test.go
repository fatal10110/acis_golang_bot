package shop

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/buffs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/deathpenalty"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/servitor"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

// The templates of the tests (aCis_datapack/data/xml ids where they are real).
const (
	selfID   = int32(0x10000001)
	merchant = int32(30001)
	lesser   = int32(1060) // Lesser Healing Potion
	soe      = int32(736)  // Scroll of Escape
	// soePrice is a Scroll of Escape's price at the tests' merchant.
	soePrice = int32(400)

	shortSword = int32(1)
	falchion   = int32(2)
	shirt      = int32(3)
	pants      = int32(4)
	bow        = int32(14)
	bowD       = int32(274)
	arrow      = int32(17)
	arrowD     = int32(1341)
	dye        = int32(4445)
	soulshot   = int32(1835)
	spiritshot = int32(2509)
	scroll     = int32(5000)
	recovery   = int32(8594) // Scroll: Recovery of the first band
	alacrity   = int32(5700) // the buff potion of the tests
	chestC     = int32(6)    // a grade C chest piece, sold nowhere

	energyStone   = int32(5589)
	spiritOre     = int32(3031)
	crystalD      = int32(1458)
	skillHeal     = int32(1401)
	skillGroup    = int32(1402)
	skillBlast    = int32(1234)
	skillCubic    = int32(1279)
	skillSummon   = int32(1111)
	skillNoCost   = int32(1204)
	skillAlacrity = int32(2012)

	fighterClass = int32(0)
)

// datapackOf is a merchant spawned at X=1000 that sells the potion, the Scroll
// of Escape, some gear, bows and arrows, and the reagents but Crystal D, which
// only an unspawned Sales Cat sells, over the items, shots and skills the tests
// read.
func datapackOf() *datapack.Datapack {
	return &datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{
			Spawns: []datapack.Spawn{{NPCID: merchant, Positions: []datapack.Position{{X: 1000}}}},
		}}},
		NPCs: map[int32]datapack.NPC{merchant: {Type: "Merchant"}, 31075: {Type: "Merchant"}},
		BuyLists: []datapack.BuyList{
			{ID: 1, NPCID: merchant, Products: []datapack.Product{
				{ItemID: lesser, Price: 20},
				{ItemID: soe, Price: soePrice},
				{ItemID: shortSword, Price: 768},
				{ItemID: falchion, Price: 244000},
				{ItemID: shirt, Price: 2430},
				{ItemID: pants, Price: 4970},
				{ItemID: bow, Price: 12500},
				{ItemID: bowD, Price: 300000},
				{ItemID: arrow, Price: 2},
				{ItemID: arrowD, Price: 3},
				{ItemID: energyStone, Price: 115},
				{ItemID: spiritOre, Price: 400},
				{ItemID: dye, Price: 1000},
				{ItemID: 1831, Price: 50},
				{ItemID: soulshot, Price: 2},
				{ItemID: spiritshot, Price: 2},
				{ItemID: recovery, Price: 150},
				{ItemID: alacrity, Price: 100},
			}},
			{ID: 5720, NPCID: 31075, Products: []datapack.Product{{ItemID: crystalD, Price: 100}}},
		},
		Items: map[int32]datapack.Item{
			shortSword: {ID: shortSword, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 768, CrystalCount: 3, Soulshots: 1, Spiritshots: 1},
			falchion:   {ID: falchion, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 244000},
			shirt:      {ID: shirt, Type: "Armor", BodyPart: "chest", Kind: "LIGHT", Price: 2430},
			pants:      {ID: pants, Type: "Armor", BodyPart: "legs", Kind: "LIGHT", Price: 4970},
			bow:        {ID: bow, Type: "Weapon", BodyPart: "lrhand", Kind: "BOW", Price: 12500},
			bowD:       {ID: bowD, Type: "Weapon", BodyPart: "lrhand", Kind: "BOW", Grade: 1, Price: 300000},
			chestC:     {ID: chestC, Type: "Armor", BodyPart: "chest", Kind: "LIGHT", Grade: 2, Price: 90000},
			arrow:      {ID: arrow, Type: "EtcItem", BodyPart: "lhand", Kind: "ARROW", Price: 2},
			arrowD:     {ID: arrowD, Type: "EtcItem", BodyPart: "lhand", Kind: "ARROW", Grade: 1, Price: 3},
		},
		EtcItems: map[int32]datapack.EtcItem{
			soulshot:   {Kind: datapack.EtcSoulshot, Weight: 1, Sellable: true},
			spiritshot: {Kind: datapack.EtcSpiritshot, Weight: 1, Sellable: true},
			alacrity:   {Kind: datapack.EtcPotion, Weight: 4, Skills: []datapack.SkillRef{{ID: skillAlacrity, Level: 1}}},
		},
		Stackable: map[int32]bool{recovery: true, alacrity: true, lesser: true, soe: true, arrow: true, arrowD: true, energyStone: true, spiritOre: true, dye: true, 1831: true, soulshot: true, spiritshot: true},
		Skills: map[datapack.SkillRef]datapack.Skill{
			{ID: skillBlast, Level: 1}:    {ItemConsumeID: energyStone, ItemConsumeCount: 3},
			{ID: skillHeal, Level: 1}:     {ItemConsumeID: spiritOre, ItemConsumeCount: 1},
			{ID: skillGroup, Level: 1}:    {ItemConsumeID: spiritOre, ItemConsumeCount: 4},
			{ID: skillCubic, Level: 1}:    {ItemConsumeID: crystalD, ItemConsumeCount: 5},
			{ID: skillNoCost, Level: 1}:   {},
			{ID: skillAlacrity, Level: 1}: {Type: "BUFF", Target: "SELF", Effects: []datapack.Effect{{Name: "Buff", StackType: "attack_time_down", StackOrder: 1, Time: 1200}}},
			{ID: skillSummon, Level: 1}:   {ItemConsumeID: crystalD, ItemConsumeCount: 1},
		},
	}
}

// rig is the shop over a world of a level 1 fighter at the origin, with the real
// use meter, shots, death penalty and needs list under it, and the datapack's
// travel map.
type rig struct {
	t     *testing.T
	w     *botclient.World
	p     *botclient.Persona
	tm    *botclient.TravelMap
	meter *usemeter.Meter
	shots *shots.Shots
	dp    *deathpenalty.Deathpenalty
	srv   *servitor.Servitor
	buffs *buffs.Buffs
	list  *needs.List
	kit   botclient.ClassKit
	s     *Shop
}

// newRig is a rig with the default persona, Escapes 2 and Refill 25 (the
// supplies the tests size), the reserve floors the budget tests use, and mod
// applied to the persona.
func newRig(t *testing.T, mod func(*botclient.Persona)) *rig {
	t.Helper()
	p := botclient.DefaultPersona()
	p.Supply = botclient.SupplyPolicy{Refill: 25, Escapes: 2}
	p.Shop.Restock = nil
	p.Shop.KeepAdena, p.Gear.KeepAdena = 1000, 10000
	if mod != nil {
		mod(&p)
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID}, t0)
	w.Self.ClassID, w.Self.Level = fighterClass, 1
	tm := botclient.NewTravelMap(datapackOf(), botclient.DefaultSupplyConfig())
	r := &rig{t: t, w: w, p: &p, tm: tm, list: &needs.List{}}
	r.meter = usemeter.New(usemeter.Deps{World: w, Persona: &p, Travel: tm})
	r.shots = shots.New(shots.Deps{World: w, Persona: &p, Cfg: &botclient.BrainConfig{Persona: p, Travel: tm}, Meter: r.meter})
	r.meter.Hooks().Shots = r.shots.Meter
	r.dp = deathpenalty.New(deathpenalty.Deps{World: w, Persona: &p, Travel: tm})
	r.srv = servitor.New(servitor.Deps{World: w, Persona: &p, Travel: tm})
	r.buffs = buffs.New(buffs.Deps{
		World: w, Persona: &p, Cfg: &botclient.BrainConfig{Persona: p, Travel: tm}, Meter: r.meter,
		Build: func() facts.Build { return facts.Build{Build: botclient.Build{Kit: r.kit}} },
	})
	r.rebuild()
	return r
}

// rebuild makes the shop again from the rig's fields, keeping its hooks off.
func (r *rig) rebuild() {
	r.s = New(Deps{
		World: r.w, Persona: r.p, Travel: r.tm, Meter: r.meter, Shots: r.shots, Deathpenalty: r.dp,
		Servitor: r.srv, Buffs: r.buffs, Needs: r.list,
		Build: func() facts.Build { return facts.Build{Build: botclient.Build{Kit: r.kit}} },
	})
}

// bag gives the bot the items, as its inventory.
func (r *rig) bag(items ...botclient.Item) {
	r.t.Helper()
	r.w.Apply(botclient.ItemList{Items: items}, t0)
}

// know gives the bot the skills at level 1.
func (r *rig) know(ids ...int32) {
	r.t.Helper()
	for _, id := range ids {
		r.w.Skills[id] = botclient.KnownSkill{ID: id, Level: 1}
	}
}

// stack is n of template tpl, carried.
func stack(tpl, n int32) botclient.Item {
	return botclient.Item{ObjectID: 5000 + tpl, TemplateID: tpl, Count: n}
}

// adena is the adena stack.
func adena(n int32) botclient.Item { return botclient.Item{ObjectID: 1, TemplateID: adenaID, Count: n} }

// wielding is a worn item of template tpl.
func wielding(tpl int32, part int32) botclient.Item {
	return botclient.Item{ObjectID: 100 + tpl, TemplateID: tpl, Count: 1, Equipped: true, BodySlot: part}
}

// provider registers fixed wants on the rig's list as the feature of layer.
func (r *rig) provider(feature string, layer int, wants ...needs.Want) {
	r.list.Add(needs.Provider{Feature: feature, Layer: layer, Wants: func() []needs.Want { return wants }})
}

// window is a buy window of the items at their prices, for money adena.
func window(money int32, items ...botwire.ShopItem) botwire.BuyList {
	return botwire.BuyList{Money: money, ListID: 1, Items: items}
}

// sells is a window item of template tpl at price.
func sells(tpl, price int32) botwire.ShopItem { return botwire.ShopItem{TemplateID: tpl, Price: price} }

// row is a purchase row.
func row(item, count int32) botwire.BuyRow { return botwire.BuyRow{Item: item, Count: count} }

// want is a want of tier t.
func want(t needs.Tier, item, count int32) needs.Want {
	return needs.Want{Row: needs.Row{Item: item, Count: count}, Tier: t}
}

// ids are the item templates of wants, in order.
func ids(ws []needs.Want) []int32 {
	out := make([]int32, len(ws))
	for i, w := range ws {
		out[i] = w.Item
	}
	return out
}
