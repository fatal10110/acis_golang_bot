package view

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The shelf's recipes (#1614): a gear recipe that takes an intermediate, the intermediate's two
// recipes (100 % and 60 %), two shot recipes and a common recipe.
const (
	shelfGear, shelfOther       int32 = 1, 2
	shelfPart, shelfPartChance  int32 = 3, 4
	shelfShot, shelfShot2       int32 = 5, 6
	shelfCommon, shelfPart2     int32 = 7, 8
	shelfPartItem, shelfOreItem int32 = 1884, 1864
)

func shelfTravel(t *testing.T) (*botclient.TravelMap, map[int32]datapack.Recipe) {
	t.Helper()
	var shots []int32
	for id, s := range botclient.BuiltinShots {
		if !s.Beginner() {
			shots = append(shots, id)
		}
	}
	if len(shots) < 2 {
		t.Fatal("the builtin table holds fewer than two shots")
	}
	rcp := func(id, product, rate int32, dwarven bool, materials ...int32) datapack.Recipe {
		r := datapack.Recipe{ID: id, Level: 1, Dwarven: dwarven, SuccessRate: rate, ScrollID: 9000 + id, Product: datapack.Ingredient{ItemID: product, Count: 1}}
		for _, m := range materials {
			r.Materials = append(r.Materials, datapack.Ingredient{ItemID: m, Count: 1})
		}
		return r
	}
	recipes := map[int32]datapack.Recipe{
		shelfGear:       rcp(shelfGear, 100, 100, true, shelfPartItem),
		shelfOther:      rcp(shelfOther, 101, 100, true, shelfOreItem),
		shelfPart:       rcp(shelfPart, shelfPartItem, 100, true, shelfOreItem),
		shelfPartChance: rcp(shelfPartChance, shelfPartItem, 60, true, shelfOreItem),
		shelfShot:       rcp(shelfShot, shots[0], 100, true, shelfOreItem),
		shelfShot2:      rcp(shelfShot2, shots[1], 100, true, shelfOreItem),
		shelfCommon:     rcp(shelfCommon, 102, 100, false, shelfOreItem),
		shelfPart2:      rcp(shelfPart2, shelfPartItem, 100, true, shelfOreItem),
	}
	return botclient.NewTravelMap(&datapack.Datapack{Recipes: recipes, Spawnlist: &datapack.Spawnlist{}}, botclient.SupplyConfig{}), recipes
}

// roster is a board roster of one entry a book, owners from 10 on.
func shelfRoster(books ...[]int32) []botclient.RosterEntry {
	var out []botclient.RosterEntry
	for i, book := range books {
		var e botclient.RosterEntry
		e.SetOwner(int32(10 + i))
		e.SetBook(book)
		out = append(out, e)
	}
	return out
}

// TestPageFull: a page is full once the book holds as many recipes of that page as the server's room,
// fifty before the server named it, whatever the other page holds.
func TestPageFull(t *testing.T) {
	_, recipes := shelfTravel(t)
	for _, tt := range []struct {
		name    string
		limits  botclient.StorageLimits
		book    []int32
		dwarven bool
		want    bool
	}{
		{name: "empty", dwarven: true},
		{name: "full at the server's room", limits: botclient.StorageLimits{DwarfRecipe: 2}, book: []int32{shelfGear, shelfOther}, dwarven: true, want: true},
		{name: "a place left", limits: botclient.StorageLimits{DwarfRecipe: 3}, book: []int32{shelfGear, shelfOther}, dwarven: true},
		{name: "a common recipe takes no dwarven place", limits: botclient.StorageLimits{DwarfRecipe: 2}, book: []int32{shelfGear, shelfCommon}, dwarven: true},
		{name: "a dwarven recipe takes no common place", limits: botclient.StorageLimits{CommonRecipe: 2}, book: []int32{shelfGear, shelfCommon}},
		{name: "the common page full", limits: botclient.StorageLimits{CommonRecipe: 1}, book: []int32{shelfGear, shelfCommon}, want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.Self.StorageLimits = tt.limits
			if got := PageFull(w, recipes, tt.book, tt.dwarven); got != tt.want {
				t.Fatalf("PageFull(%v, dwarven %v) = %v, want %v", tt.book, tt.dwarven, got, tt.want)
			}
		})
	}
}

// TestShelfTakes: a recipe's scroll is taken while its page has a place and fewer than two other
// workshops (the recipe drive's count) know it, and past two when it is the workshop's first shot or
// an intermediate its book needs and does not make.
func TestShelfTakes(t *testing.T) {
	if EnoughKnowers != 2 {
		t.Fatalf("EnoughKnowers = %d, want the drive's two", EnoughKnowers)
	}
	two := func(id int32) [][]int32 { return [][]int32{{id}, {id}} }
	for _, tt := range []struct {
		name   string
		book   []int32
		room   int32
		roster [][]int32
		self   bool // the first roster entry is the bot's own
		recipe int32
		want   bool
	}{
		{name: "nobody knows it", recipe: shelfOther, want: true},
		{name: "one knows it", roster: [][]int32{{shelfOther}}, recipe: shelfOther, want: true},
		{name: "two know it", roster: two(shelfOther), recipe: shelfOther},
		{name: "the own entry does not count", roster: two(shelfOther), self: true, recipe: shelfOther, want: true},
		{name: "a full page", book: []int32{shelfGear}, room: 1, recipe: shelfOther},
		{name: "a full page takes no first shot", book: []int32{shelfGear}, room: 1, recipe: shelfShot},
		{name: "a full page takes no needed intermediate", book: []int32{shelfGear}, room: 1, recipe: shelfPart},
		{name: "the first shot", roster: two(shelfShot), recipe: shelfShot, want: true},
		{name: "a second shot", book: []int32{shelfShot}, roster: two(shelfShot2), recipe: shelfShot2},
		{name: "an intermediate the book needs", book: []int32{shelfGear}, roster: two(shelfPart), recipe: shelfPart, want: true},
		{name: "an intermediate nothing of the book takes", book: []int32{shelfOther}, roster: two(shelfPart), recipe: shelfPart},
		{name: "an intermediate the book makes", book: []int32{shelfGear, shelfPart}, roster: two(shelfPart2), recipe: shelfPart2},
		{name: "a chance recipe of it is never crafted", book: []int32{shelfGear}, roster: two(shelfPartChance), recipe: shelfPartChance},
		{name: "a chance recipe in the book makes it not", book: []int32{shelfGear, shelfPartChance}, roster: two(shelfPart), recipe: shelfPart, want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := shelfTravel(t)
			w := newWorld(t)
			w.Self.ObjectID = 1
			if tt.self {
				w.Self.ObjectID = 10
			}
			w.Self.StorageLimits.DwarfRecipe = tt.room
			w.Recipes.Dwarven = tt.book
			if got := NewShelf(w, m, shelfRoster(tt.roster...)).Takes(tt.recipe); got != tt.want {
				t.Fatalf("Takes(%d) = %v, want %v", tt.recipe, got, tt.want)
			}
		})
	}
	if w := newWorld(t); !NewShelf(w, nil, nil).Takes(shelfGear) || !(Shelf{}).Takes(shelfGear) {
		t.Error("without a travel map, and the zero Shelf, every recipe is taken")
	}
}
