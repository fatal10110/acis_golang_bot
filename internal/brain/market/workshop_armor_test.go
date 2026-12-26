package market

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The armor chain's fixture (#1574): a boots made of a gem and three of the grocer's X, the one
// a spawned merchant sells, beside three dearer pieces whose ore no merchant sells, all learned.
const (
	wsBoots                            int32 = 9301
	wsBootsRcp                         int32 = 9321
	wsDearA, wsDearB, wsDearC          int32 = 9302, 9303, 9304
	wsDearRcpA, wsDearRcpB, wsDearRcpC int32 = 9322, 9323, 9324
)

// newArmorRig is newWorkshopRig with the boots (price 1000, cheaper than every other piece) and
// the three dearer pieces (20000, 19000, 18000, ore 50 each) in the book, carrying items.
func newArmorRig(t *testing.T, items ...botclient.Item) *rig {
	t.Helper()
	return newArmorRigWith(t, nil, items...)
}

// newArmorRigWith is newArmorRig over a datapack edit makes (nil: none).
func newArmorRigWith(t *testing.T, edit func(dp *datapack.Datapack), items ...botclient.Item) *rig {
	t.Helper()
	dp := workshopDatapack()
	dp.Recipes[wsBootsRcp] = datapack.Recipe{
		ID: wsBootsRcp, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsGem, Count: 1}, {ItemID: chainX, Count: 3}}, Product: datapack.Ingredient{ItemID: wsBoots, Count: 1},
	}
	for rcp, p := range map[int32]int32{wsDearRcpA: wsDearA, wsDearRcpB: wsDearB, wsDearRcpC: wsDearC} {
		dp.Recipes[rcp] = datapack.Recipe{
			ID: rcp, Level: 1, SuccessRate: 100, Dwarven: true,
			Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 50}}, Product: datapack.Ingredient{ItemID: p, Count: 1},
		}
	}
	for id, price := range map[int32]int32{wsBoots: 1000, wsDearA: 20000, wsDearB: 19000, wsDearC: 18000} {
		dp.Prices[id] = price
	}
	if edit != nil {
		edit(dp)
	}
	r := newRigDP(t, dp, func(p *botclient.Persona) {
		p.Features |= 1 << botclient.FeatureWorkshop
		p.Workshop.TownMax = time.Hour
	}, append([]botclient.Item{adena(1000000)}, items...)...)
	r.useWarehouse()
	r.w.Skills[172] = botclient.KnownSkill{ID: 172, Level: 1}
	r.w.Recipes = botclient.RecipeBook{Dwarven: []int32{wsBootsRcp, wsDearRcpA, wsDearRcpB, wsDearRcpC}, DwarvenKnown: true, CommonKnown: true}
	r.m.d.Hooks.WorkshopGear = func() map[int32]int64 {
		return map[int32]int64{wsBoots: 1, wsDearA: 1, wsDearB: 1, wsDearC: 1}
	}
	r.know()
	return r
}

// TestPlanWorkshopBuysArmor: a gear target whose chain lacks only what a spawned merchant sells
// has the shop errand buy it (ore), however low the target's value among the learned ones; a
// chain that lacks a part as well sends every lack to the stores (lacks) and plans no purchase.
func TestPlanWorkshopBuysArmor(t *testing.T) {
	gem := botclient.Item{ObjectID: 21, TemplateID: wsGem, Count: 1}
	tests := []struct {
		name  string
		items []botclient.Item
		lacks []datapack.Ingredient
		ore   []datapack.Ingredient
	}{
		{
			name:  "the gem held: the X is the shop errand's, ahead of the dearer chains",
			items: []botclient.Item{gem},
			lacks: []datapack.Ingredient{{ItemID: wsOre, Count: 100}},
			ore:   []datapack.Ingredient{{ItemID: chainX, Count: 3}},
		},
		{
			name:  "no gem: the dearer chains plan the ore, the boots wait",
			lacks: []datapack.Ingredient{{ItemID: wsOre, Count: 150}},
		},
		{
			// A chain that lacks nothing needs no purchase: it keeps its place by value, behind the
			// dearer ones, which plan their ore.
			name:  "the boots whole: no slot ahead of the dearer chains",
			items: []botclient.Item{gem, {ObjectID: 22, TemplateID: chainX, Count: 3}},
			lacks: []datapack.Ingredient{{ItemID: wsOre, Count: 150}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newArmorRig(t, tc.items...)
			r.m.planWorkshopWants(t0)
			c := r.m.buys
			if !slices.Equal(c.lacks, tc.lacks) || !slices.Equal(c.ore, tc.ore) {
				t.Fatalf("lacks %v ore %v, want %v and %v", c.lacks, c.ore, tc.lacks, tc.ore)
			}
		})
	}
}

// TestPlanWorkshopBuysArmorUnbuilt: a gear target whose chain would not be crafted once the shop
// errand bought its lack (craftplan.Build refuses it) plans no purchase and takes no slot ahead of
// the dearer chains: a material without a reference price, a recipe over the max MP.
func TestPlanWorkshopBuysArmorUnbuilt(t *testing.T) {
	gem := botclient.Item{ObjectID: 21, TemplateID: wsGem, Count: 1}
	tests := []struct {
		name  string
		edit  func(dp *datapack.Datapack)
		maxMP int32
	}{
		{name: "the merchant's X has no reference price", edit: func(dp *datapack.Datapack) { delete(dp.Prices, chainX) }},
		{name: "the recipe costs more MP than the bot has", maxMP: 10, edit: func(dp *datapack.Datapack) {
			rcp := dp.Recipes[wsBootsRcp]
			rcp.MPCost = 50
			dp.Recipes[wsBootsRcp] = rcp
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newArmorRigWith(t, tc.edit, gem)
			r.w.Self.MaxMP = tc.maxMP
			r.m.planWorkshopWants(t0)
			c := r.m.buys
			want := []datapack.Ingredient{{ItemID: wsOre, Count: 150}}
			if !slices.Equal(c.lacks, want) || len(c.ore) != 0 {
				t.Fatalf("lacks %v ore %v, want %v and none", c.lacks, c.ore, want)
			}
		})
	}
}
