package botclient

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// newShotWorkshopBrain is newWorkshopBrain as an Artisan's workshop (Create
// Item 2) carrying a million adena and items, with only the Soulshot D and
// Spiritshot D recipes in its book, their ore sold by a spawned grocer, the
// shots, ore and Crystal D at their datapack reference prices, its sell
// store at 90-120 % and its private warehouse looked at, holding stored.
func newShotWorkshopBrain(t *testing.T, stored []WarehouseItem, items ...Item) *Brain {
	t.Helper()
	b := newWorkshopBrain(t, time.Hour, time.Hour, append([]Item{adenaStack(1000000)}, items...)...)
	m := b.cfg.Travel
	m.recipes = maps.Clone(wsRecipes)
	maps.Copy(m.recipes, shotRecipes)
	m.craftItems = indexCraftItems(m.recipes)
	m.prices[soulshotD], m.prices[spiritshotD], m.prices[soulOre], m.prices[spiritOre], m.prices[crystalD] = 10, 18, 250, 400, 650
	m.spawnedSold[soulOre], m.spawnedSold[spiritOre] = true, true
	b.persona.Workshop.ProductMarkupMin, b.persona.Workshop.ProductMarkupMax = 90, 120
	b.world.Recipes.Dwarven = []int32{20, 317}
	b.world.Skills[skillCreateItem] = KnownSkill{ID: skillCreateItem, Level: 2}
	b.wh.private = WarehouseStatus{Known: true, Contents: stored}
	b.ws.planned = false
	return b
}

// TestWorkshopShotOre (#879): the workshop plans a shot craft only with the
// Crystal D it holds, carried or stored, one craft per crystal, the best
// value first (Spiritshot D, 100 at 18); its ore goes to the shop errand's
// workshop tier for a spawned grocer, and no Crystal D is ever a want.
func TestWorkshopShotOre(t *testing.T) {
	crystal := func(n int32) Item { return Item{ObjectID: 900, TemplateID: crystalD, Count: n} }
	tests := []struct {
		name   string
		stored []WarehouseItem
		items  []Item
		want   []buyRow
	}{
		{name: "no Crystal D"},
		{name: "one Crystal D carried", items: []Item{crystal(1)}, want: []buyRow{{Item: spiritOre, Count: 3}}},
		{name: "two Crystal D stored", stored: []WarehouseItem{{ObjectID: 700, TemplateID: crystalD, Count: 2}}, want: []buyRow{{Item: soulOre, Count: 3}, {Item: spiritOre, Count: 3}}},
		{name: "Crystal D and the ore carried", items: []Item{crystal(1), {ObjectID: 901, TemplateID: spiritOre, Count: 3}}},
		{name: "the ore stored, one short", items: []Item{crystal(1)}, stored: []WarehouseItem{{ObjectID: 701, TemplateID: spiritOre, Count: 2}}, want: []buyRow{{Item: spiritOre, Count: 1}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newShotWorkshopBrain(t, tt.stored, tt.items...)
			b.planWorkshopWants(t0)
			if got := b.workshopOre(); !slices.Equal(got, tt.want) {
				t.Errorf("workshopOre = %+v, want %+v", got, tt.want)
			}
			if got := b.workshopWants(); slices.ContainsFunc(got, func(w want) bool { return w.most == 0 }) {
				t.Errorf("market wants %+v, want no material (only scrolls): the ore is the grocer's, the crystal never bought", got)
			}
			var shop []want
			for _, w := range b.wants(false) {
				if w.tier == tierWorkshop {
					shop = append(shop, w)
				}
			}
			if len(shop) != len(tt.want) {
				t.Errorf("shop errand's workshop tier %+v, want the ore %+v", shop, tt.want)
			}
		})
	}
}

// TestWorkshopShotCraft (#879): the craft step's plan makes a shot only from
// a Crystal D and the ore carried, Spiritshot D only at the sell store's top
// markup (shotDemand), its reference-price margin being none; the stock
// request withdraws a stored crystal and ore for it; the product is held and
// listed at the session's markup, and the keep hook holds one Crystal D per
// learned shot recipe back from the sell store.
func TestWorkshopShotCraft(t *testing.T) {
	crystal := Item{ObjectID: 900, TemplateID: crystalD, Count: 1}
	soul, spirit := Item{ObjectID: 901, TemplateID: soulOre, Count: 3}, Item{ObjectID: 902, TemplateID: spiritOre, Count: 3}
	tests := []struct {
		name   string
		items  []Item
		markup int
		want   []int32
	}{
		{name: "Soulshot D from a crystal and Soul Ore", items: []Item{crystal, soul}, markup: 120, want: []int32{soulshotD}},
		{name: "Spiritshot D from a crystal and Spirit Ore", items: []Item{crystal, spirit}, markup: 120, want: []int32{spiritshotD}},
		{name: "Spiritshot D at reference prices", items: []Item{crystal, spirit}, markup: 100},
		{name: "ore without a crystal", items: []Item{soul, spirit}, markup: 120},
		{name: "a crystal without ore", items: []Item{crystal}, markup: 120},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newShotWorkshopBrain(t, nil, tt.items...)
			b.persona.Workshop.ProductMarkupMax = tt.markup
			plan := craftplan.Build(b.workshopInput(b.craftStock(), map[int32]int64{}), craftplan.DefaultConfig())
			var got []int32
			for _, c := range plan.Chains {
				got = append(got, c.Product)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("crafted %v, want %v", got, tt.want)
			}
		})
	}

	b := newShotWorkshopBrain(t, []WarehouseItem{{ObjectID: 700, TemplateID: crystalD, Count: 1}, {ObjectID: 701, TemplateID: soulOre, Count: 5}})
	want := []WarehouseRow{{TemplateID: crystalD, Count: 1}, {TemplateID: soulOre, Count: 3}}
	if got := b.workshopStock().Withdraw; !slices.Equal(got, want) {
		t.Errorf("stock request withdraws %+v, want %+v", got, want)
	}

	shots := Item{ObjectID: 910, TemplateID: soulshotD, Count: 156}
	crystals := Item{ObjectID: 911, TemplateID: crystalD, Count: 5}
	b = newShotWorkshopBrain(t, nil, shots, crystals)
	if !b.productItem(shots) || !b.workshopHold(shots) {
		t.Errorf("Soulshot D: product %v held %v, want both", b.productItem(shots), b.workshopHold(shots))
	}
	if got := b.productPrice(soulshotD, 120); got != 12 {
		t.Errorf("Soulshot D at 120 %%: %d, want 12", got)
	}
	if got := b.spareCrystals(crystalD); got != 3 {
		t.Errorf("spare Crystal D = %d, want 3: one held for each shot recipe", got)
	}
}

// TestWorkshopShotNoCrystalWant (#879): a shot recipe lacking its Crystal D
// is no material want: neither the buy store's needs (buyNeeds) nor the
// hunt's shortfall (huntShortfall) name the crystal, or the shot's ore,
// until the workshop holds the crystal; then only the ore is lacking.
func TestWorkshopShotNoCrystalWant(t *testing.T) {
	crystal := Item{ObjectID: 900, TemplateID: crystalD, Count: 1}
	tests := []struct {
		name  string
		items []Item
		ore   bool
	}{
		{name: "no Crystal D"},
		{name: "one Crystal D carried", items: []Item{crystal}, ore: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newShotWorkshopBrain(t, nil, tt.items...)
			buy, hunt := b.buyNeeds(), b.huntShortfall()
			if buy[crystalD] > 0 || hunt[crystalD] {
				t.Errorf("buy needs %v, hunt lacks %v: want no Crystal D", buy, hunt)
			}
			if got := buy[soulOre] > 0 || buy[spiritOre] > 0; got != tt.ore {
				t.Errorf("buy needs %v: shot ore %v, want %v", buy, got, tt.ore)
			}
			if got := hunt[soulOre] || hunt[spiritOre]; got != tt.ore {
				t.Errorf("hunt lacks %v: shot ore %v, want %v", hunt, got, tt.ore)
			}
		})
	}
}
