package market

import (
	"maps"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The shipped datapack's Mithril Boots (#1574, recipe 96 of recipes.xml): eight designs, eight
// Crafted Leather, a High Grade Suede, forty Crystal D and nine Gemstone D, which a spawned
// merchant sells.
const (
	bootsRcp                                                 int32 = 96
	bootsItem, design, leather, suede, gemstoneD, bootsCrysD int32 = 62, 1958, 1894, 1885, 2130, 1458
)

// shippedBootsRig is a workshop of Create Item 4 with max MP 400 and Mithril Boots in its book
// over the shipped datapack and a keeper of the private warehouse, carrying items, looked at the
// warehouse. The datapack is shared and read: the rig's own copy of the datapack struct has the
// keeper and no html pages (the warehouse look takes any keeper then).
func shippedBootsRig(t *testing.T, items ...botclient.Item) *rig {
	t.Helper()
	return shippedBootsRigWith(t, nil, items...)
}

// shippedBootsRigWith is shippedBootsRig over a copy of the datapack's recipes that edit changes
// (nil: none).
func shippedBootsRigWith(t *testing.T, edit func(recipes map[int32]datapack.Recipe), items ...botclient.Item) *rig {
	t.Helper()
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatal(err)
	}
	d := *dp
	d.NPCs = maps.Clone(dp.NPCs)
	if edit != nil {
		d.Recipes = maps.Clone(dp.Recipes)
		edit(d.Recipes)
	}
	d.NPCs[keeper] = datapack.NPC{Type: "WarehouseKeeper"}
	sl := *dp.Spawnlist
	sl.Makers = append(slices.Clone(sl.Makers), &datapack.Maker{Spawns: []datapack.Spawn{{NPCID: keeper, Positions: []datapack.Position{{X: 100}}}}})
	d.Spawnlist, d.HTML = &sl, nil
	r := newRigDP(t, &d, func(p *botclient.Persona) {
		p.Features |= 1 << botclient.FeatureWorkshop
		p.Workshop.TownMax = time.Hour
		p.Spots.RecipeValueMax = 100000
	}, append([]botclient.Item{adena(1000000)}, items...)...)
	r.useWarehouse()
	r.w.Skills[172] = botclient.KnownSkill{ID: 172, Level: 4}
	r.w.Self.MaxMP = 400
	r.w.Recipes = botclient.RecipeBook{Dwarven: []int32{bootsRcp}, DwarvenKnown: true, CommonKnown: true}
	r.m.d.Hooks.WorkshopGear = func() map[int32]int64 {
		g := make(map[int32]int64)
		for id := range r.tm.Gear() {
			g[id] = 1
		}
		return g
	}
	r.know()
	return r
}

// TestPlanWorkshopBuysShippedBoots plans the shipped Mithril Boots chain of a workshop that knows
// its recipe: with nothing held every base material is a lack the market errand looks for in the
// players' stores, the Gemstone D among them; with every part held but the Gemstone D, the nine
// Gemstone D are the shop errand's, as a spawned merchant sells them (#1574).
func TestPlanWorkshopBuysShippedBoots(t *testing.T) {
	parts := []botclient.Item{
		{ObjectID: 11, TemplateID: design, Count: 8},
		{ObjectID: 12, TemplateID: leather, Count: 8},
		{ObjectID: 13, TemplateID: suede, Count: 1},
		{ObjectID: 14, TemplateID: bootsCrysD, Count: 40},
	}
	tests := []struct {
		name  string
		items []botclient.Item
		lacks []datapack.Ingredient
		ore   []datapack.Ingredient
	}{
		{
			name:  "nothing held",
			lacks: []datapack.Ingredient{{ItemID: bootsCrysD, Count: 40}, {ItemID: suede, Count: 1}, {ItemID: leather, Count: 8}, {ItemID: design, Count: 8}, {ItemID: gemstoneD, Count: 9}},
		},
		{
			name:  "the designs missing: the gemstone waits",
			items: parts[1:],
			lacks: []datapack.Ingredient{{ItemID: design, Count: 8}, {ItemID: gemstoneD, Count: 9}},
		},
		{name: "every part held", items: parts, ore: []datapack.Ingredient{{ItemID: gemstoneD, Count: 9}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := shippedBootsRig(t, tt.items...)
			if !r.tm.SpawnedSold()[gemstoneD] {
				t.Fatal("fixture: no spawned merchant sells the Gemstone D")
			}
			r.m.planWorkshopWants(t0)
			c := &r.m.buys
			if !slices.Equal(c.lacks, tt.lacks) || !slices.Equal(c.ore, tt.ore) {
				t.Fatalf("plan = lacks %v ore %v, want lacks %v ore %v", c.lacks, c.ore, tt.lacks, tt.ore)
			}
			var want []needs.Row
			for _, g := range tt.ore {
				want = append(want, needs.Row{Item: g.ItemID, Count: g.Count})
			}
			if got := r.m.WorkshopOre(); !slices.Equal(got, want) {
				t.Fatalf("the shop errand's rows = %v, want %v", got, want)
			}
		})
	}
}

// TestShippedBootsTarget: Mithril Boots is a learned target of Create Item 4 at its reference
// price. The test logs (go test -v) where it ranks among the workshop's targets when every
// dwarven C-grade armor recipe of craft level 4 or less is in the book, the best
// workshopCrafts of which the market plans the buys of, for the trace of #1574.
func TestShippedBootsTarget(t *testing.T) {
	r := shippedBootsRig(t)
	empty := map[int32]int64{}
	got := craftplan.Targets(view.WorkshopInput(r.w, r.p, r.tm, empty, empty), r.m.workshopGear())
	rank := slices.IndexFunc(got, func(g craftplan.Target) bool { return g.Product == bootsItem })
	if rank < 0 || !got[rank].Learned || got[rank].Value != 126000 {
		t.Fatalf("targets = %+v, want the boots among them, learned, at 126000", got)
	}
	book := cArmorBook(r)
	r.w.Recipes.Dwarven = book
	all := craftplan.Targets(view.WorkshopInput(r.w, r.p, r.tm, empty, empty), r.m.workshopGear())
	rank, n := 0, 0
	for _, tg := range all {
		if !tg.Learned {
			continue
		}
		n++
		if tg.Product != bootsItem && tg.Value > 126000 {
			rank++
		}
	}
	if len(book) != 23 || n != 23 || rank != 13 {
		t.Fatalf("%d C-grade armor recipes in the book, %d learned targets, %d dearer than the boots: want 23, 23, 13", len(book), n, rank)
	}
}

// cArmorBook is every dwarven C-grade armor recipe of craft level 4 or less of the datapack
// (shields, helmets, gloves, boots and jewels included), ascending: the 23 pieces of #1574, the
// boots (recipe 96) the 14th by value.
func cArmorBook(r *rig) []int32 {
	var book []int32
	for id, rcp := range r.tm.Recipes() {
		if g, ok := r.tm.Gear()[rcp.Product.ItemID]; ok && rcp.Dwarven && rcp.Level <= 4 && g.Grade() == 2 && g.Tmpl().Type == "Armor" {
			book = append(book, id)
		}
	}
	slices.Sort(book)
	return book
}

// TestPlanWorkshopBuysBootsBehindDearerTargets: a workshop that knows every C-grade armor recipe
// of craft level 4 or less, and holds every part of the Mithril Boots but the Gemstone D, still
// plans the shop errand's nine: the boots, the 14th of the 23 learned targets by value, wait for
// a purchase only, so they stand ahead of the dearer chains whose parts it does not hold (#1574).
func TestPlanWorkshopBuysBootsBehindDearerTargets(t *testing.T) {
	r := shippedBootsRig(t,
		botclient.Item{ObjectID: 11, TemplateID: design, Count: 8}, botclient.Item{ObjectID: 12, TemplateID: leather, Count: 8},
		botclient.Item{ObjectID: 13, TemplateID: suede, Count: 1}, botclient.Item{ObjectID: 14, TemplateID: bootsCrysD, Count: 40})
	r.w.Recipes.Dwarven = cArmorBook(r)
	r.m.planWorkshopWants(t0)
	want := []datapack.Ingredient{{ItemID: gemstoneD, Count: 9}}
	if got := r.m.buys.ore; !slices.Equal(got, want) {
		t.Fatalf("ore = %v, want %v (lacks %v)", got, want, r.m.buys.lacks)
	}
}

// TestPlanWorkshopBuysBootsOverMaxMP: the shipped Mithril Boots recipe costs 138 MP, so a
// workshop of max MP 100 never crafts it and the shop errand buys no Gemstone D for it (#1574).
func TestPlanWorkshopBuysBootsOverMaxMP(t *testing.T) {
	r := shippedBootsRig(t,
		botclient.Item{ObjectID: 11, TemplateID: design, Count: 8}, botclient.Item{ObjectID: 12, TemplateID: leather, Count: 8},
		botclient.Item{ObjectID: 13, TemplateID: suede, Count: 1}, botclient.Item{ObjectID: 14, TemplateID: bootsCrysD, Count: 40})
	r.w.Self.MaxMP = 100
	r.m.planWorkshopWants(t0)
	if got := r.m.buys.ore; len(got) != 0 {
		t.Fatalf("ore = %v, want none: the recipe costs more MP than the workshop has", got)
	}
}
