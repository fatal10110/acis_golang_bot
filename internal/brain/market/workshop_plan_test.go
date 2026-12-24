package market

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The workshop plan's fixture: a sword made of two ore, an axe of three ore (both learned),
// a helm of three gems and a shield of nine ore (a recipe level 5, out of reach of Create
// Item 1), and a Spiritshot D craft of a Crystal D and three of the grocer's X (the ore a
// spawned merchant sells).
const (
	wsSword, wsAxe, wsHelm, wsShield             int32 = 9101, 9104, 9102, 9103
	wsOre, wsGem                                 int32 = 9111, 9112
	wsSwordRcp, wsAxeRcp, wsHelmRcp, wsShieldRcp int32 = 9121, 9124, 9122, 9123
	wsHelmScroll, wsShieldScroll                 int32 = 9132, 9133
	wsShotRcp                                    int32 = 9140
	crystalD                                     int32 = 1458
	spiritshotD                                  int32 = 2510
)

// workshopDatapack is datapackOf with the plan's recipes, their products at their prices.
func workshopDatapack() *datapack.Datapack {
	dp := datapackOf()
	dp.Recipes = map[int32]datapack.Recipe{
		wsSwordRcp:  {ID: wsSwordRcp, Level: 1, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: wsSword, Count: 1}},
		wsAxeRcp:    {ID: wsAxeRcp, Level: 1, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 3}}, Product: datapack.Ingredient{ItemID: wsAxe, Count: 1}},
		wsHelmRcp:   {ID: wsHelmRcp, ScrollID: wsHelmScroll, Level: 1, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: wsGem, Count: 3}}, Product: datapack.Ingredient{ItemID: wsHelm, Count: 1}},
		wsShieldRcp: {ID: wsShieldRcp, ScrollID: wsShieldScroll, Level: 5, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 9}}, Product: datapack.Ingredient{ItemID: wsShield, Count: 1}},
		wsShotRcp:   {ID: wsShotRcp, Level: 1, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: crystalD, Count: 1}, {ItemID: chainX, Count: 3}}, Product: datapack.Ingredient{ItemID: spiritshotD, Count: 100}},
	}
	for id, price := range map[int32]int32{wsSword: 5000, wsAxe: 4000, wsHelm: 3000, wsShield: 9000, wsOre: 10, wsGem: 20, crystalD: 650, spiritshotD: 18} {
		dp.Prices[id] = price
	}
	return dp
}

// newWorkshopRig is a rig that plays the workshop: Create Item 1, the sword and axe
// recipes in its book, a million adena, the gear products of the plan as the workshop's
// gear, and the private warehouse looked at, holding stored.
func newWorkshopRig(t *testing.T, stored []botclient.WarehouseItem, items ...botclient.Item) *rig {
	t.Helper()
	r := newRigDP(t, workshopDatapack(), func(p *botclient.Persona) {
		p.Features |= 1 << botclient.FeatureWorkshop
		p.Workshop.TownMax = time.Hour
		p.Spots.RecipeValueMax = 100000
	}, append([]botclient.Item{adena(1000000)}, items...)...)
	r.useWarehouse()
	r.w.Skills[172] = botclient.KnownSkill{ID: 172, Level: 1}
	r.w.Recipes = botclient.RecipeBook{Dwarven: []int32{wsSwordRcp, wsAxeRcp}, DwarvenKnown: true, CommonKnown: true}
	r.m.d.Hooks.WorkshopGear = func() map[int32]int64 {
		return map[int32]int64{wsSword: 1, wsAxe: 1, wsHelm: 1, wsShield: 1, spiritshotD: 1}
	}
	r.know(stored...)
	return r
}

func ore(n int32) botclient.WarehouseItem {
	return botclient.WarehouseItem{ObjectID: 700, TemplateID: wsOre, Count: n}
}

// TestPlanWorkshopBuys plans the workshop's own buys: each learned target's missing base
// material against the stock the targets before it leave, a scroll of a target not learned
// at most at its value, and the ore of a shot a spawned merchant sells for the shop errand.
func TestPlanWorkshopBuys(t *testing.T) {
	crystal := func(n int32) botclient.Item { return botclient.Item{ObjectID: 900, TemplateID: crystalD, Count: n} }
	scrollOf := func(id int32, most int64) needs.Want {
		return needs.Want{Row: needs.Row{Item: id, Count: 1}, Tier: needs.TierWorkshop, Most: most}
	}
	tests := []struct {
		name   string
		stored []botclient.WarehouseItem
		items  []botclient.Item
		edit   func(r *rig)
		lacks  []datapack.Ingredient
		ore    []datapack.Ingredient
		wants  []needs.Want
	}{
		{
			// The sword (5000) takes its two ore of the stock, the axe (4000) finds one of
			// the three it needs: it lacks two of the three.
			name: "the stock is spent by the target before", stored: []botclient.WarehouseItem{ore(3)},
			lacks: []datapack.Ingredient{{ItemID: wsOre, Count: 2}},
			wants: []needs.Want{want(needs.TierWorkshop, wsOre, 2), scrollOf(wsHelmScroll, 3000)},
		},
		{
			name: "the stock covers both", stored: []botclient.WarehouseItem{ore(5)},
			wants: []needs.Want{scrollOf(wsHelmScroll, 3000)},
		},
		{
			// The carried ore comes first, the stored ore after it.
			name: "the carried stock first", stored: []botclient.WarehouseItem{ore(1)}, items: []botclient.Item{{ObjectID: 800, TemplateID: wsOre, Count: 2}},
			lacks: []datapack.Ingredient{{ItemID: wsOre, Count: 2}},
			wants: []needs.Want{want(needs.TierWorkshop, wsOre, 2), scrollOf(wsHelmScroll, 3000)},
		},
		{
			name: "the scroll at the capped value", stored: []botclient.WarehouseItem{ore(5)},
			edit:  func(r *rig) { r.p.Spots.RecipeValueMax = 2500 },
			wants: []needs.Want{scrollOf(wsHelmScroll, 2500)},
		},
		{
			name: "no scroll the bot carries", stored: []botclient.WarehouseItem{ore(5)}, items: []botclient.Item{{ObjectID: 801, TemplateID: wsHelmScroll, Count: 1}},
		},
		{
			// Create Item 5 reaches the shield (9000), which is worth more than the helm:
			// room for one recipe on the dwarven page (two held, three of room) takes one scroll.
			name: "room for one scroll: the better target's", stored: []botclient.WarehouseItem{ore(20)},
			edit: func(r *rig) {
				r.w.Skills[172] = botclient.KnownSkill{ID: 172, Level: 5}
				r.w.Self.StorageLimits.DwarfRecipe = 3
			},
			wants: []needs.Want{scrollOf(wsShieldScroll, 9000)},
		},
		{
			name: "the book is full: no scroll", stored: []botclient.WarehouseItem{ore(5)},
			edit: func(r *rig) { r.w.Self.StorageLimits.DwarfRecipe = 2 },
		},
		{
			// A Crystal D carried: the shot (Spiritshot D, 18 x 100) is the best target; its
			// three X are a spawned merchant's, so the shop errand's ore, no market want.
			name: "a shot's ore a spawned merchant sells", stored: []botclient.WarehouseItem{ore(5)}, items: []botclient.Item{crystal(1)},
			edit:  func(r *rig) { r.w.Recipes.Dwarven = append(r.w.Recipes.Dwarven, wsShotRcp) },
			ore:   []datapack.Ingredient{{ItemID: chainX, Count: 3}},
			wants: []needs.Want{scrollOf(wsHelmScroll, 3000)},
		},
		{
			name: "no crystal: the shot plans no ore", stored: []botclient.WarehouseItem{ore(5)},
			edit:  func(r *rig) { r.w.Recipes.Dwarven = append(r.w.Recipes.Dwarven, wsShotRcp) },
			wants: []needs.Want{scrollOf(wsHelmScroll, 3000)},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newWorkshopRig(t, tc.stored, tc.items...)
			if tc.edit != nil {
				tc.edit(r)
			}
			r.m.planWorkshopWants(t0)
			c := r.m.buys
			if !slices.Equal(c.lacks, tc.lacks) || !slices.Equal(c.ore, tc.ore) {
				t.Fatalf("lacks %v ore %v, want %v and %v", c.lacks, c.ore, tc.lacks, tc.ore)
			}
			if got := r.m.WorkshopWants(); !slices.Equal(got, tc.wants) {
				t.Fatalf("WorkshopWants = %+v, want %+v", got, tc.wants)
			}
			var wantOre []needs.Row
			for _, g := range tc.ore {
				wantOre = append(wantOre, needs.Row{Item: g.ItemID, Count: g.Count})
			}
			if got := r.m.WorkshopOre(); !slices.Equal(got, wantOre) {
				t.Fatalf("WorkshopOre = %v, want %v", got, wantOre)
			}
		})
	}
}

// TestPlanWorkshopBuysUnknown plans nothing before the private warehouse was looked at.
func TestPlanWorkshopBuysUnknown(t *testing.T) {
	r := newWorkshopRig(t, nil)
	r.wh = nil
	r.useWarehouse() // a fresh warehouse that has not looked
	r.m.d.Hooks.WorkshopGear = func() map[int32]int64 { return map[int32]int64{wsSword: 1, wsHelm: 1} }
	r.m.planWorkshopWants(t0)
	if got := r.m.WorkshopWants(); len(got) != 0 || len(r.m.WorkshopOre()) != 0 {
		t.Fatalf("WorkshopWants = %+v before the look, want none", got)
	}
}

// TestWorkshopBuysRows buys what the plan wants from a store window: the ore at most at its
// reference price and the scroll at most at the target's value, never MaxOverReference past
// them, the ore not wanted once carried.
func TestWorkshopBuysRows(t *testing.T) {
	r := newWorkshopRig(t, []botclient.WarehouseItem{ore(1)})
	r.m.d.Hooks.WorkshopGear = func() map[int32]int64 { return map[int32]int64{wsSword: 1, wsHelm: 1} }
	r.m.planWorkshopWants(t0)
	scroll := botclient.StoreItem{ObjectID: 2, TemplateID: wsHelmScroll, Count: 1, Price: 3000}
	tests := []struct {
		name  string
		items []botclient.StoreItem
		want  []botwire.StoreRow
	}{
		{
			name: "ore at its reference price, scroll at the target's value",
			items: []botclient.StoreItem{
				{ObjectID: 1, TemplateID: wsOre, Count: 5, Price: 10, ReferencePrice: 10},
				scroll,
			},
			want: []botwire.StoreRow{{Object: 1, Count: 1, Price: 10}, {Object: 2, Count: 1, Price: 3000}},
		},
		{
			name: "over either: nothing",
			items: []botclient.StoreItem{
				{ObjectID: 1, TemplateID: wsOre, Count: 5, Price: 11, ReferencePrice: 10},
				{ObjectID: 2, TemplateID: wsHelmScroll, Count: 1, Price: 3001, ReferencePrice: 2500},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := r.m.marketRows(botclient.PrivateStoreListSell{OwnerID: seller, BuyerAdena: 1000000, Items: tc.items})
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("marketRows = %+v, want %+v", got, tc.want)
			}
		})
	}
	// The ore bought: wanted no more.
	r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 960, TemplateID: wsOre, Count: 1}}}}, t0)
	if got := r.m.WorkshopWants(); len(got) != 1 || got[0].Item != wsHelmScroll {
		t.Fatalf("WorkshopWants = %+v after the ore came, want the scroll alone", got)
	}
}
