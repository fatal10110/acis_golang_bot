package workshop

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// capBase is a base material the top recipe lists alone; capItem is item i (of 4) of a level of
// the deep graph, level 0 the base.
const capBase int32 = 40001

const capRecipe int32 = 40999

func capItem(level, i int32) int32 { return 41000 + level*100 + i }

// capGraph is a graph of levels levels over four base items, the shape of the project's deepDP
// (internal/brain/project/exhausted_test.go): every item of a level is made by two 100 % recipes from
// three items of the level below, and capRecipe makes a weapon from capBase and three items of the
// top level. It returns the recipes, their ids and the product. Five levels plan in some 22000
// nodes, seven run out of the planner's 200000.
func capGraph(levels int32) (map[int32]datapack.Recipe, []int32, int32) {
	recipes := map[int32]datapack.Recipe{}
	var book []int32
	id := int32(40100)
	for level := int32(1); level < levels; level++ {
		for i := range int32(4) {
			for v := range int32(2) {
				r := datapack.Recipe{ID: id, Level: 1, MPCost: 10, SuccessRate: 100, Dwarven: true, Product: datapack.Ingredient{ItemID: capItem(level, i), Count: 1}}
				for k := range int32(3) {
					r.Materials = append(r.Materials, datapack.Ingredient{ItemID: capItem(level-1, (i+v+k)%4), Count: 2})
				}
				recipes[id] = r
				book = append(book, id)
				id++
			}
		}
	}
	product := capItem(levels, 0)
	top := datapack.Recipe{ID: capRecipe, Level: 1, MPCost: 10, SuccessRate: 100, Dwarven: true, Product: datapack.Ingredient{ItemID: product, Count: 1}}
	top.Materials = []datapack.Ingredient{{ItemID: capBase, Count: 2}}
	for i := range int32(3) {
		top.Materials = append(top.Materials, datapack.Ingredient{ItemID: capItem(levels-1, i), Count: 2})
	}
	recipes[capRecipe] = top
	return recipes, append(book, capRecipe), product
}

// TestStockRequestPlanCap: a craft whose plan runs out of work is not picked, though the plan lists
// nothing lacking and the warehouse holds every base material; the same graph two levels shallower
// is picked (#1523).
func TestStockRequestPlanCap(t *testing.T) {
	for _, tt := range []struct {
		levels int32
		picked bool
	}{{5, true}, {7, false}} {
		recipes, book, product := capGraph(tt.levels)
		r := newRigWith(t, func(dp *datapack.Datapack) {
			dp.Recipes = recipes
			dp.Items[product] = datapack.Item{ID: product, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 90000}
			dp.Prices[product] = 90000
		})
		r.w.Recipes.Dwarven = book
		stored := []botclient.WarehouseItem{{ObjectID: 700, TemplateID: capBase, Count: 5}}
		for i := range int32(4) {
			stored = append(stored, botclient.WarehouseItem{ObjectID: 701 + i, TemplateID: capItem(0, i), Count: 1_000_000_000})
		}
		r.wh.private = botclient.WarehouseStatus{Known: true, Contents: stored}
		got := r.ws.stockRequest(t0).Withdraw
		// A picked craft withdraws the two units of capBase it takes, else the keep set's one;
		// the other base materials only for a picked craft.
		base := int32(1)
		if tt.picked {
			base = 2
		}
		deep := slices.ContainsFunc(got, func(r Row) bool { return r.TemplateID == capItem(0, 0) })
		if !slices.Contains(got, Row{TemplateID: capBase, Count: base}) || deep != tt.picked {
			t.Errorf("%d levels: withdraw %v, want the craft picked %v", tt.levels, got, tt.picked)
		}
	}
}
