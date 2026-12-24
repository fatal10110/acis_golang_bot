package workshop

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestGearDemand: the targets' candidate gear weighs one and one more for each piece of the market
// board's demand naming it; a demand for an item no recipe makes adds none.
func TestGearDemand(t *testing.T) {
	r, reg := board(t)
	piece := func(item int32) botclient.DemandPiece {
		var p botclient.DemandPiece
		p.SetItem(item)
		p.SetMost(10)
		p.SetUnits(1)
		return p
	}
	if got := r.ws.Gear()[wsSword]; got != 1 {
		t.Fatalf("the sword weighs %d with no demand, want 1", got)
	}
	reg.SetDemand(otherBot, []botclient.DemandPiece{piece(wsSword), piece(wsStone)})
	reg.SetDemand(otherBot+1, []botclient.DemandPiece{piece(wsSword)})
	got := r.ws.Gear()
	if got[wsSword] != 3 || got[wsHelm] != 1 {
		t.Fatalf("weights sword %d helm %d, want 3 and 1", got[wsSword], got[wsHelm])
	}
	if _, ok := got[wsStone]; ok {
		t.Error("an item no recipe makes is a candidate")
	}
}

// TestKeepSetsKey: the keep sets are computed again when the book or a craft level changed: a
// recipe above the craft level joins the products when the level reaches it, a recipe of the common
// page joins when the page and its craft come.
func TestKeepSetsKey(t *testing.T) {
	const (
		lvl2, lvl2Rcp int32 = 9201, 9221
		com, comRcp   int32 = 9202, 9222
	)
	edit := func(dp *datapack.Datapack) {
		dp.Recipes[lvl2Rcp] = datapack.Recipe{
			ID: lvl2Rcp, ScrollID: lvl2Rcp + 10, Level: 2, SuccessRate: 100, Dwarven: true,
			Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: lvl2, Count: 1},
		}
		dp.Recipes[comRcp] = datapack.Recipe{
			ID: comRcp, ScrollID: comRcp + 10, Level: 1, SuccessRate: 100,
			Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: com, Count: 1},
		}
		dp.Items[lvl2] = datapack.Item{ID: lvl2, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 8000}
		dp.Items[com] = datapack.Item{ID: com, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 7000}
		dp.Prices[lvl2], dp.Prices[com] = 8000, 7000
	}
	t.Run("the dwarven craft level", func(t *testing.T) {
		r := newRigWith(t, edit)
		r.w.Recipes.Dwarven = []int32{wsSwordRcp, lvl2Rcp}
		delete(r.w.Skills, skillCreateItem)
		if r.ws.keepSets(t0).products[wsSword] {
			t.Fatal("a recipe is a product with no Create Item")
		}
		r.w.Skills[skillCreateItem] = botclient.KnownSkill{ID: skillCreateItem, Level: 1}
		if !r.ws.keepSets(t0).products[wsSword] {
			t.Fatal("the sword is no product with Create Item: the sets are stale")
		}
	})
	t.Run("the common page", func(t *testing.T) {
		r := newRigWith(t, edit)
		r.w.Skills[skillCommonCraft] = botclient.KnownSkill{ID: skillCommonCraft, Level: 1}
		if r.ws.keepSets(t0).products[com] {
			t.Fatal("a recipe not in the book is a product")
		}
		r.w.Recipes.Common = []int32{comRcp}
		if !r.ws.keepSets(t0).products[com] {
			t.Fatal("the common recipe is no product: the sets are stale")
		}
	})
	t.Run("the common craft level", func(t *testing.T) {
		r := newRigWith(t, edit)
		r.w.Recipes.Common = []int32{comRcp}
		if r.ws.keepSets(t0).products[com] {
			t.Fatal("a common recipe is a product with no Common Craft")
		}
		r.w.Skills[skillCommonCraft] = botclient.KnownSkill{ID: skillCommonCraft, Level: 1}
		if !r.ws.keepSets(t0).products[com] {
			t.Fatal("the common recipe is no product with Common Craft: the sets are stale")
		}
	})
	t.Run("the dwarven page", func(t *testing.T) {
		r := newRigWith(t, edit)
		r.w.Recipes.Dwarven = []int32{wsSwordRcp}
		r.ws.keepSets(t0)
		r.w.Recipes.Dwarven = []int32{wsSwordRcp, wsHelmRcp}
		if !r.ws.keepSets(t0).products[wsHelm] {
			t.Fatal("the helm is no product once learned: the sets are stale")
		}
	})
}

// TestKeepSetsNoAdena: adena a recipe takes is no material to keep nor to stock.
func TestKeepSetsNoAdena(t *testing.T) {
	r := newRigWith(t, func(dp *datapack.Datapack) {
		rcp := dp.Recipes[wsSwordRcp]
		rcp.Materials = append(slices.Clone(rcp.Materials), datapack.Ingredient{ItemID: adenaID, Count: 500})
		dp.Recipes[wsSwordRcp] = rcp
	})
	k := r.ws.keepSets(t0)
	if !k.materials[wsOre] || k.materials[adenaID] || k.base[adenaID] {
		t.Fatalf("materials %v base %v, want the ore and no adena", k.materials, k.base)
	}
}

// TestScrollsOfNone: a recipe with no scroll teaches nothing: template 0 is no recipe scroll.
func TestScrollsOfNone(t *testing.T) {
	r := newRigWith(t, func(dp *datapack.Datapack) {
		rcp := dp.Recipes[wsHelmRcp]
		rcp.ScrollID = 0
		dp.Recipes[wsHelmRcp] = rcp
	})
	if r.ws.recipeScroll(0) || !r.ws.recipeScroll(wsSwordScroll) {
		t.Fatal("a recipe with no scroll is one, or the sword's is not")
	}
}

// TestLearnLowestFirst: with several scrolls it can register, the workshop hands the lowest
// template, whatever the order the inventory holds them in.
func TestLearnLowestFirst(t *testing.T) {
	r := newRig(t, stack(300, wsHelmScroll, 1), stack(301, wsSwordScroll, 1))
	r.w.Recipes.Dwarven = nil
	for i := range 40 {
		if got := r.ws.Learn(botclient.LearnResult{}); got != wsSwordScroll {
			t.Fatalf("call %d: scroll %d, want the lowest, %d", i, got, wsSwordScroll)
		}
	}
}

// TestWireTownSpells: a persona with no town spells keeps its own keep hook; one with them has the
// workshop's, which keeps the gear it crystallizes.
func TestWireTownSpells(t *testing.T) {
	r := newRigWith(t, dGear)
	r.w.Skills[skillCrystallizeID] = botclient.KnownSkill{ID: skillCrystallizeID, Level: 1}
	r.w.Recipes.Dwarven = []int32{wsHelmRcp}
	r.ws.planned = false
	sword := Item{ObjectID: 41, TemplateID: wsSword, Count: 1}
	if !r.cfg.Persona.Holds(r.w, sword).Keep {
		t.Fatal("the wrapped hook does not keep a looted piece to crystallize")
	}
	p := botclient.WorkshopPersona()
	p.Workshop.TownMax = 0
	cfg := *r.cfg
	cfg.Persona = p
	cfg.Persona.Holds = nil
	New(Deps{World: r.w, Persona: &cfg.Persona, Cfg: &cfg}).Wire()
	if cfg.Persona.Holds != nil {
		t.Error("a persona with no town spells was wrapped")
	}
}

const (
	skillCrystallizeID int32 = 248
	skillCommonCraft   int32 = 1320
)

// TestSmallReads: the trade's reads of the workshop: its sessions step needs the town spell, a
// refused scroll is told.
func TestSmallReads(t *testing.T) {
	r := newRig(t)
	r.ws.town, r.ws.step = false, stepSessions
	if r.ws.WorkshopSessions() {
		t.Error("the hunting spell is the sessions step")
	}
	r.ws.town = true
	if !r.ws.WorkshopSessions() {
		t.Error("the town spell's sessions step is not")
	}
	r.ws.refused = map[int32]bool{wsSwordScroll: true}
	if !r.ws.ScrollRefused(wsSwordScroll) || r.ws.ScrollRefused(wsHelmScroll) {
		t.Error("the refused scroll is not told")
	}
}

// TestCrystalWorthLevel: gear is worth crystallizing at the bot's Crystallize level, none with the
// skill unknown.
func TestCrystalWorthLevel(t *testing.T) {
	r := newRigWith(t, dGear)
	sword := Item{ObjectID: 40, TemplateID: wsSword, Count: 1}
	if r.ws.crystalWorth(sword) {
		t.Fatal("gear is worth crystallizing with no Crystallize skill")
	}
	r.w.Skills[skillCrystallizeID] = botclient.KnownSkill{ID: skillCrystallizeID, Level: 1}
	if !r.ws.crystalWorth(sword) {
		t.Fatal("D-grade gear is not worth crystallizing with the skill")
	}
}

// TestStampProductsGates: a product is stamped only when carried unequipped, a learned target's
// and D-grade gear.
func TestStampProductsGates(t *testing.T) {
	tests := []struct {
		name  string
		edit  func(dp *datapack.Datapack)
		items []Item
		skill bool
		want  bool
	}{
		{name: "a D-grade product", edit: dGear, items: []Item{stack(40, wsSword, 1)}, skill: true, want: true},
		{name: "equipped", edit: dGear, items: []Item{{ObjectID: 40, TemplateID: wsSword, Count: 1, Equipped: true}}, skill: true},
		{name: "D-grade gear no target makes", edit: gearEdit, items: []Item{stack(40, wsShield, 1)}, skill: true},
		{name: "not D-grade", items: []Item{stack(40, wsSword, 1)}, skill: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRigWith(t, tt.edit, tt.items...)
			if tt.skill {
				r.w.Skills[skillCrystallizeID] = botclient.KnownSkill{ID: skillCrystallizeID, Level: 1}
			}
			r.cfg.Persona.Workshop.ProductAge = time.Hour
			r.ws.StampProducts(t0)
			if _, ok := r.ws.productSeen[40]; ok != tt.want {
				t.Fatalf("stamped %v, want %v", ok, tt.want)
			}
		})
	}
}

// TestCraftStepStamps: the craft step stamps the products it carries before it plans.
func TestCraftStepStamps(t *testing.T) {
	r := newRigWith(t, dGear, stack(40, wsSword, 1), stack(200, wsOre, 4))
	r.w.Skills[skillCrystallizeID] = botclient.KnownSkill{ID: skillCrystallizeID, Level: 1}
	r.ws.Rotate(t0)
	r.ws.step, r.ws.deadline = stepCraft, t0.Add(stepTimeout)
	r.ws.craftStep(at(time.Second))
	if _, ok := r.ws.productSeen[40]; !ok {
		t.Fatal("the craft step did not stamp the sword it carries")
	}
}

// TestInspectTargetsCap: at most inspectTargets targets are listed, and the book's rooms are the
// pages'.
func TestInspectTargetsCap(t *testing.T) {
	r := newRigWith(t, func(dp *datapack.Datapack) {
		for i := range 12 {
			item, rcp := int32(9300+i), int32(9400+i)
			dp.Recipes[rcp] = datapack.Recipe{
				ID: rcp, ScrollID: rcp + 100, Level: 1, SuccessRate: 100, Dwarven: true,
				Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 1}}, Product: datapack.Ingredient{ItemID: item, Count: 1},
			}
			dp.Items[item] = datapack.Item{ID: item, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: int32(1000 + i)}
			dp.Prices[item] = int32(1000 + i)
		}
	})
	got, _ := r.ws.Inspect(t0)
	if len(got.Targets) != inspectTargets {
		t.Fatalf("%d targets, want the %d best", len(got.Targets), inspectTargets)
	}
	dwarven, common := view.BookRoom(r.w)
	if got.DwarvenRoom != dwarven || got.CommonRoom != common || dwarven == 0 {
		t.Fatalf("rooms %d and %d, want %d and %d", got.DwarvenRoom, got.CommonRoom, dwarven, common)
	}
	if got.Targets[0].Value < got.Targets[len(got.Targets)-1].Value {
		t.Error("the targets are not best first")
	}
}

// planned gives the rig's workshop a multisell whose planned exchange is offer.
func (r *rig) planned(offer multisell.Offer) {
	ms := multisell.New(multisell.Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg, Clock: &fakeClock{now: t0}})
	ms.Hooks().CrystalBatch = func() (multisell.Offer, bool) { return offer, true }
	r.ws.d.Multisell = ms
}

// TestStockRequestExchange: the crystals of the planned exchange are withdrawn, Crystal D then C,
// as far as the private warehouse holds them, and never deposited.
func TestStockRequestExchange(t *testing.T) {
	r := newRig(t)
	r.planned(multisell.Offer{Crystals: [2]int64{3, 2}})
	r.wh.private = botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{
		{ObjectID: 800, TemplateID: botclient.CrystalD, Count: 5}, {ObjectID: 801, TemplateID: botclient.CrystalC, Count: 1},
	}}
	got := r.ws.stockRequest(t0)
	want := []Row{{TemplateID: botclient.CrystalD, Count: 3}, {TemplateID: botclient.CrystalC, Count: 1}}
	if !slices.Equal(got.Withdraw, want) {
		t.Fatalf("withdraw %v, want %v: three of Crystal D's five, the one Crystal C of two", got.Withdraw, want)
	}
	r = newRig(t)
	r.planned(multisell.Offer{Crystals: [2]int64{3, 2}})
	r.wh.private = botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{
		{ObjectID: 800, TemplateID: botclient.CrystalD, Count: 2}, {ObjectID: 801, TemplateID: botclient.CrystalC, Count: 1},
	}}
	got = r.ws.stockRequest(t0)
	want = []Row{{TemplateID: botclient.CrystalD, Count: 2}, {TemplateID: botclient.CrystalC, Count: 1}}
	if !slices.Equal(got.Withdraw, want) {
		t.Fatalf("withdraw %v, want %v: what the warehouse holds, no more", got.Withdraw, want)
	}
}

// TestCrystalLootExchange: gear the planned exchange takes as an ingredient is kept for it, not to
// crystallize.
func TestCrystalLootExchange(t *testing.T) {
	r := newRigWith(t, dGear)
	r.w.Skills[skillCrystallizeID] = botclient.KnownSkill{ID: skillCrystallizeID, Level: 1}
	sword := Item{ObjectID: 40, TemplateID: wsSword, Count: 1}
	if !r.ws.crystalLoot(sword) {
		t.Fatal("a D-grade sword is not crystal loot")
	}
	r.planned(multisell.Offer{Gear: []int32{wsSword}})
	if r.ws.crystalLoot(sword) || !r.ws.crystalWorth(sword) {
		t.Fatalf("loot %v worth %v, want it kept for the exchange but worth crystallizing", r.ws.crystalLoot(sword), r.ws.crystalWorth(sword))
	}
}

// gearEdit makes the sword, the shield and the helm D-grade gear worth crystallizing, of the
// weights the room tests need.
func gearEdit(dp *datapack.Datapack) {
	for id, w := range map[int32]int32{wsSword: 100, wsShield: 10, wsHelm: 10} {
		it := dp.Items[id]
		it.Grade, it.CrystalCount, it.Weight = 1, 100, w
		dp.Items[id] = it
	}
	dp.Prices[botclient.CrystalD] = 650
}

// TestGearRows: the stock request withdraws the unwanted gear of the private warehouse for the
// craft step to crystallize, in template order, never a learned target's product (the helm), and no
// more weight than half the load leaves room for (the weight guard).
func TestGearRows(t *testing.T) {
	tests := []struct {
		name          string
		maxLoad, load int32
		level         int32
		want          []Row
	}{
		{name: "no weight limit", level: 1, want: []Row{{TemplateID: wsSword, Count: 2}, {TemplateID: wsShield, Count: 1}}},
		{name: "room for one sword", maxLoad: 1000, load: 400, level: 1, want: []Row{{TemplateID: wsSword, Count: 1}}},
		{name: "no room", maxLoad: 1000, load: 500, level: 1},
		{name: "no Crystallize", level: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRigWith(t, gearEdit)
			r.w.Recipes.Dwarven = []int32{wsHelmRcp}
			if tt.level > 0 {
				r.w.Skills[skillCrystallizeID] = botclient.KnownSkill{ID: skillCrystallizeID, Level: tt.level}
			}
			r.w.Self.MaxLoad, r.w.Self.Load = tt.maxLoad, tt.load
			r.wh.private = botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{
				{ObjectID: 800, TemplateID: wsShield, Count: 1}, {ObjectID: 801, TemplateID: wsSword, Count: 2}, {ObjectID: 802, TemplateID: wsHelm, Count: 1},
			}}
			for range 30 {
				if got := r.ws.gearRows(); !slices.Equal(got, tt.want) {
					t.Fatalf("rows %v, want %v", got, tt.want)
				}
			}
		})
	}
}

// TestKeepSetsStepMaterials: the materials of a chain's steps are kept, the intermediate product
// among them.
func TestKeepSetsStepMaterials(t *testing.T) {
	const blade, bladeRcp int32 = 9107, 9128
	r := newRigWith(t, func(dp *datapack.Datapack) {
		dp.Recipes[bladeRcp] = datapack.Recipe{
			ID: bladeRcp, ScrollID: bladeRcp + 10, Level: 1, SuccessRate: 100, Dwarven: true,
			Materials: []datapack.Ingredient{{ItemID: wsSword, Count: 1}}, Product: datapack.Ingredient{ItemID: blade, Count: 1},
		}
		dp.Items[blade] = datapack.Item{ID: blade, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 9000}
		dp.Prices[blade] = 9000
	})
	r.w.Recipes.Dwarven = []int32{wsSwordRcp, bladeRcp}
	k := r.ws.keepSets(t0)
	if !k.materials[wsSword] || !k.materials[wsOre] || k.base[wsSword] || !k.base[wsOre] {
		t.Fatalf("materials %v base %v, want the sword among the materials and the ore alone a base", k.materials, k.base)
	}
}
