package spots

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The hunt fixture's templates: Full Plate Armor, its recipe and the recipe's
// scroll, the ore it takes and the far toads' template.
const (
	huntPlate       int32 = 356
	huntPlateRcp    int32 = 9141
	huntPlateScroll int32 = 2231
	huntOre         int32 = 1864
	huntToad              = toadNPC + 2
	createItem      int32 = 172
)

// huntRig is a level 6 squire playing the workshop with Create Item 1 and a
// book of the one recipe, whose ore the far toads drop in a DROP category. The
// workshop's gear is its hook's: the plate. Each of mods changes the datapack before the travel
// map is built.
func huntRig(t *testing.T, scroll bool, mods ...func(*datapack.Datapack)) *rig {
	t.Helper()
	recipes := map[int32]datapack.Recipe{huntPlateRcp: {
		ID: huntPlateRcp, ScrollID: huntPlateScroll, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: huntOre, Count: 2}}, Product: datapack.Ingredient{ItemID: huntPlate, Count: 1},
	}}
	dp := &datapack.Datapack{
		Recipes: recipes,
		Prices:  map[int32]int32{huntPlate: 1_000_000, huntOre: 300},
		NPCs:    map[int32]datapack.NPC{huntToad: dropsOf(datapack.DropKindDrop, 50, huntOre, 20, 1, 3)},
	}
	near, far := tiToads27, tiToads27
	near.Maker, far.Maker = "near", "far"
	far.Mobs = []datapack.Mob{{NPCID: huntToad, Level: 5, Count: 5, Combat: giantToad}}
	far.Monsters = far.Mobs
	for _, mod := range mods {
		mod(dp)
	}
	r := newRig(t, squire6, 0, dp, near, far)
	r.p.Workshop = botclient.WorkshopPolicy{HuntMin: time.Hour, HuntMax: time.Hour, TownMin: time.Hour, TownMax: time.Hour, Reach: 8000}
	r.w.Recipes = botclient.RecipeBook{DwarvenKnown: true, CommonKnown: true}
	r.w.Skills[createItem] = botclient.KnownSkill{ID: createItem, Level: 1}
	r.hooks.WorkshopGear = func() map[int32]int64 { return map[int32]int64{huntPlate: 1} }
	if !scroll {
		r.w.Recipes.Dwarven = []int32{huntPlateRcp}
	}
	return r
}

// TestHuntShortfall checks the hunt's materials against the stock (#826): a
// learned target's base material is wanted, at its reference price by
// HuntWeight, only while the inventory and the private warehouse together lack
// it for a craft; held in full, carried, stored or split, it adds no hunt
// value.
func TestHuntShortfall(t *testing.T) {
	carry := func(n int32) func(r *rig) {
		return func(r *rig) {
			r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 900, TemplateID: huntOre, Count: n}}}, t0)
		}
	}
	store := func(n int32) func(r *rig) {
		return func(r *rig) {
			r.hooks.Stored = func() []botclient.WarehouseRow { return []botclient.WarehouseRow{{TemplateID: huntOre, Count: n}} }
		}
	}
	for _, tt := range []struct {
		name   string
		edits  []func(r *rig)
		wanted bool
	}{
		{name: "none held: wanted", wanted: true},
		{name: "one carried: wanted", edits: []func(r *rig){carry(1)}, wanted: true},
		{name: "one stored: wanted", edits: []func(r *rig){store(1)}, wanted: true},
		{name: "two carried: held in full", edits: []func(r *rig){carry(2)}},
		{name: "two stored: held in full", edits: []func(r *rig){store(2)}},
		{name: "one carried, one stored: held in full", edits: []func(r *rig){carry(1), store(1)}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := huntRig(t, false)
			for _, e := range tt.edits {
				e(r)
			}
			s := unpriced(r.spots())
			got, ok := s.HuntWants(at(0))[huntOre]
			if ok != tt.wanted {
				t.Fatalf("ore wanted %v (worth %v), want %v", ok, got, tt.wanted)
			}
			if exp := 300 * r.p.Spots.HuntWeight; ok && got != exp {
				t.Fatalf("ore worth %v, want %v", got, exp)
			}
			// The far toads' ore sells for something either way: the want adds
			// what its worth is above that.
			far, plain := s.HuntValue(1, s.HuntWants(at(0))), s.HuntValue(1, nil)
			if tt.wanted && far <= plain {
				t.Errorf("the far spot is worth %v wanted, %v unwanted: the want ranks it higher", far, plain)
			}
			if !tt.wanted && far != plain {
				t.Errorf("the far spot is worth %v, %v with no want: nothing wanted adds nothing", far, plain)
			}
		})
	}
}

// TestHuntShortfallCache checks the shortfall is planned again only on a change
// (#826): further hunt wants reuse it, a change of an item no recipe uses keeps
// it, and a change of the crafting stock, carried or stored, or of the book
// plans it again.
func TestHuntShortfallCache(t *testing.T) {
	r := huntRig(t, false)
	s := r.spots()
	id := func(m map[int32]bool) uintptr { return reflect.ValueOf(m).Pointer() }
	first := s.huntShortfall()
	if !first[huntOre] || id(s.huntShortfall()) != id(first) {
		t.Fatal("ore not wanted with none held, or planned again with nothing changed")
	}
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 901, TemplateID: 57, Count: 5}}}, t0)
	if id(s.huntShortfall()) != id(first) {
		t.Error("a change of an item no recipe uses plans it again")
	}
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 900, TemplateID: huntOre, Count: 2}}}, t0)
	held := s.huntShortfall()
	if held[huntOre] || id(held) == id(first) {
		t.Error("two ore carried: planned again, and no longer lacking")
	}
	r.hooks.Stored = func() []botclient.WarehouseRow { return []botclient.WarehouseRow{{TemplateID: huntOre, Count: 1}} }
	s.hooks = r.hooks
	if id(s.huntShortfall()) == id(held) {
		t.Error("a change of the stored craft items keeps the old plan")
	}
	before := s.huntShortfall()
	r.w.Recipes.Dwarven = nil
	if id(s.huntShortfall()) == id(before) {
		t.Error("a change of the book keeps the old plan")
	}
	// A deletion and a learn leave the book's size (#1614).
	r.w.Recipes.Dwarven = []int32{1}
	before = s.huntShortfall()
	r.w.Recipes.Dwarven = []int32{2}
	if id(s.huntShortfall()) == id(before) {
		t.Error("a book of the same size keeps the old plan")
	}
}

// TestHuntScrollWorth holds the recipe scroll of a target the bot has not
// learned as a want at the target's worth (#826): its value (product price x
// demand weight, 1 with no board demand) capped by RecipeValueMax, by
// HuntWeight, whatever the chain's margin (a product priced under its
// materials' cost, 100 against 2 x 300 ore, is still wanted at its price); and
// nothing once it carries or stores the scroll.
func TestHuntScrollWorth(t *testing.T) {
	for _, tt := range []struct {
		name  string
		price int32
		want  float64
	}{
		{name: "value above the cap: RecipeValueMax", price: 1_000_000, want: 200_000},
		{name: "value below the cap: the value", price: 50_000, want: 50_000},
		{name: "margin not positive: the value", price: 100, want: 100},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := huntRig(t, true)
			r.cfg.Travel.Prices()[huntPlate] = tt.price
			if r.p.Spots.RecipeValueMax != 200_000 || r.p.Spots.HuntWeight != 1 {
				t.Fatalf("fixture cap %d weight %v, want 200000 and 1", r.p.Spots.RecipeValueMax, r.p.Spots.HuntWeight)
			}
			if got := r.spots().HuntWants(at(0))[huntPlateScroll]; got != tt.want {
				t.Fatalf("scroll worth %v, want %v", got, tt.want)
			}
		})
	}
	r := huntRig(t, true)
	s := r.spots()
	if _, ok := s.HuntWants(at(0))[huntPlateScroll]; !ok {
		t.Fatalf("the scroll of an unlearned target is not wanted: %v", s.HuntWants(at(0)))
	}
	r.hooks.Stored = func() []botclient.WarehouseRow {
		return []botclient.WarehouseRow{{TemplateID: huntPlateScroll, Count: 1}}
	}
	s.hooks = r.hooks
	if _, ok := s.HuntWants(at(0))[huntPlateScroll]; ok {
		t.Error("a scroll stored is hunted")
	}
}

// TestHuntTargets holds the published targets: sorted, kept for
// huntTargetsEvery, computed again after it.
func TestHuntTargets(t *testing.T) {
	r := huntRig(t, true)
	s := r.spots()
	ids, spoils := s.HuntTargets(at(0))
	if !slices.Contains(ids, huntPlateScroll) || !slices.IsSorted(ids) || spoils {
		t.Fatalf("targets %v %v, want the scroll, sorted, no spoil", ids, spoils)
	}
	r.hooks.Stored = func() []botclient.WarehouseRow {
		return []botclient.WarehouseRow{{TemplateID: huntPlateScroll, Count: 1}}
	}
	s.hooks = r.hooks
	if got, _ := s.HuntTargets(at(huntTargetsEvery - time.Second)); !slices.Equal(got, ids) {
		t.Errorf("targets %v inside the window, want the kept %v", got, ids)
	}
	if got, _ := s.HuntTargets(at(huntTargetsEvery)); slices.Contains(got, huntPlateScroll) {
		t.Errorf("targets %v after the window, want them computed again", got)
	}
}
