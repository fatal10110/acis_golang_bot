package store

import (
	"math"
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The workshop's branches the walk tests leave to a narrower table: the order of the list's rules,
// the rows kept for the board, the fee and the value of a craft.

const (
	xT, xRcp         = int32(9105), int32(9126)
	bladeT, bladeRcp = int32(9106), int32(9127)
)

// chainData makes the sword of a blade, which a recipe of its own makes of ore, and adds a recipe of
// a dear product (xT, 90000) no target makes.
func chainData(dp *datapack.Datapack) {
	r := dp.Recipes[swordRcp]
	r.Materials = []datapack.Ingredient{{ItemID: bladeT, Count: 1}}
	dp.Recipes[swordRcp] = r
	dp.Recipes[bladeRcp] = dataRecipe(bladeRcp, bladeT)
	dp.Recipes[xRcp] = dataRecipe(xRcp, xT)
	dp.Prices[xT], dp.Prices[bladeT] = 90000, 10
}

// mfOrder is the recipes the workshop lists for a manage list naming book, after setup took the
// rig's gear, books and board.
func mfOrder(t testing.TB, edit func(dp *datapack.Datapack), setup func(s *srig), book ...int32) (*srig, []int32) {
	t.Helper()
	s := newSessionRig(t, edit, adena(1000))
	if setup != nil {
		setup(s)
	}
	s.rig.s.kind = Manufacture
	s.rig.s.setStep(askManage)
	var rs []botwire.WorkshopRecipe
	for i, id := range book {
		rs = append(rs, botwire.WorkshopRecipe{RecipeID: id, Index: int32(i)})
	}
	s.ss.WorkshopManageList(botclient.RecipeShopManageList{OwnerID: selfID, Dwarven: true, Book: rs}, t0)
	var ids []int32
	for _, r := range s.ss.workshopRows() {
		ids = append(ids, r.RecipeID)
	}
	return s, ids
}

func TestWorkshopRowsOrder(t *testing.T) {
	tests := []struct {
		name  string
		edit  func(dp *datapack.Datapack)
		setup func(s *srig)
		book  []int32
		want  []int32
	}{
		{
			name:  "a target's recipe, its intermediates, the next target, then the rest by value",
			edit:  chainData,
			setup: func(s *srig) { s.w.Recipes.Dwarven = []int32{swordRcp, helmRcp, bladeRcp} },
			book:  []int32{xRcp, bladeRcp, helmRcp, swordRcp},
			want:  []int32{swordRcp, bladeRcp, helmRcp, xRcp},
		},
		{
			name:  "a target whose recipe is not learned is no target",
			edit:  extraRecipes,
			setup: func(s *srig) { s.gear[swordBT] = 1 },
			book:  []int32{swordBRcp, helmRcp},
			want:  []int32{helmRcp, swordBRcp},
		},
		{
			name: "the board's demand names an item: the recipes of the book making it come before the rest",
			setup: func(s *srig) {
				s.gear = map[int32]int64{}
				s.demand(helmT, 0)
			},
			book: []int32{swordRcp, helmRcp},
			want: []int32{helmRcp, swordRcp},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, got := mfOrder(t, tt.edit, tt.setup, tt.book...); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("recipes %v, want %v", got, tt.want)
			}
		})
	}
}

// TestWorkshopRowsKept: the rows kept for the board carry the recipe, its product and its fee, and
// the cheapest craft's MP; a list again replaces them, an empty one leaves none.
func TestWorkshopRowsKept(t *testing.T) {
	s := newMfRig(t)
	s.ss.workshopRows()
	row := func(recipe, product, fee int32) botclient.MarketCraftRow {
		var r botclient.MarketCraftRow
		r.SetRecipe(recipe)
		r.SetProduct(product)
		r.SetFee(fee)
		return r
	}
	if want := []botclient.MarketCraftRow{row(swordRcp, swordT, 1000), row(helmRcp, helmT, 100)}; !reflect.DeepEqual(s.ss.craft.rows, want) {
		t.Errorf("rows %+v, want %+v", s.ss.craft.rows, want)
	}
	s.ss.craft.book = nil
	if got := s.ss.workshopRows(); len(got) != 0 || len(s.ss.craft.rows) != 0 || s.ss.craft.cheapest != 0 {
		t.Errorf("an empty list: rows %v kept %v cheapest %d, want none", got, s.ss.craft.rows, s.ss.craft.cheapest)
	}
}

// TestWorkshopFee: a craft's value is its product's reference price times the yield (at least one),
// its fee a percent of it, at least FeeMin and at most the largest int32.
func TestWorkshopFee(t *testing.T) {
	const (
		yield0, yield3, dear = int32(9140), int32(9141), int32(9142)
	)
	s := newSessionRig(t, func(dp *datapack.Datapack) {
		for id, n := range map[int32]int32{yield0: 0, yield3: 3, dear: 1} {
			r := dataRecipe(id, swordT)
			r.Product.Count = n
			dp.Recipes[id] = r
		}
		dp.Prices[swordT] = 1000
	}, adena(1000))
	if got := s.ss.productValue(yield0); got != 1000 {
		t.Errorf("value of a craft yielding none = %d, want one unit's", got)
	}
	if got := s.ss.productValue(yield3); got != 3000 {
		t.Errorf("value of a craft yielding 3 = %d, want 3000", got)
	}
	s = newSessionRig(t, func(dp *datapack.Datapack) {
		dp.Recipes[dear] = dataRecipe(dear, swordT)
		dp.Prices[swordT] = math.MaxInt32
	}, adena(1000))
	s.cfg.Persona.Workshop.FeePercent = 200
	if got := s.ss.workshopFee(dear); got != math.MaxInt32 {
		t.Errorf("fee = %d, want the largest int32", got)
	}
}

// TestManufacturePacketsNoRows: a workshop whose book names no recipe the travel map knows writes no
// list.
func TestManufacturePacketsNoRows(t *testing.T) {
	s := newSessionRig(t, nil, adena(1000))
	if got := s.ss.Packets(Manufacture, false).List(); got != nil {
		t.Errorf("list %x with no recipe named, want none", got)
	}
	s = newMfRig(t)
	if got := s.ss.Packets(Manufacture, false).List(); got == nil {
		t.Error("no list with recipes named")
	}
}
