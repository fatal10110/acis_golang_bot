package spots

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The chain of the hunt's intermediate scrolls (#1593): the plate takes two parts, a part three
// subs, a sub two deeps and a deep one ore, each with its recipe.
const (
	chainPart, chainSub, chainDeep                   int32 = 990001, 990002, 990003
	chainPartRcp, chainSubRcp, chainDeepRcp          int32 = 902, 903, 904
	chainPartScroll, chainSubScroll, chainDeepScroll int32 = 990011, 990012, 990013
)

// chainHuntRig is huntRig over that chain with book as its dwarven book, the far toads dropping
// the part's recipe scroll.
func chainHuntRig(t *testing.T, book ...int32) *rig {
	t.Helper()
	recipe := func(id, scroll, material, count, product int32) datapack.Recipe {
		return datapack.Recipe{
			ID: id, ScrollID: scroll, Level: 1, SuccessRate: 100, Dwarven: true,
			Materials: []datapack.Ingredient{{ItemID: material, Count: count}}, Product: datapack.Ingredient{ItemID: product, Count: 1},
		}
	}
	dp := &datapack.Datapack{
		Recipes: map[int32]datapack.Recipe{
			huntPlateRcp: recipe(huntPlateRcp, huntPlateScroll, chainPart, 2, huntPlate),
			chainPartRcp: recipe(chainPartRcp, chainPartScroll, chainSub, 3, chainPart),
			chainSubRcp:  recipe(chainSubRcp, chainSubScroll, chainDeep, 2, chainSub),
			chainDeepRcp: recipe(chainDeepRcp, chainDeepScroll, huntOre, 1, chainDeep),
		},
		Prices: map[int32]int32{huntPlate: 1_000_000, chainPart: 1000, chainSub: 100, chainDeep: 10, huntOre: 5},
		NPCs:   map[int32]datapack.NPC{huntToad: dropsOf(datapack.DropKindDrop, 50, chainPartScroll, 20, 1, 1)},
	}
	near, far := tiToads27, tiToads27
	near.Maker, far.Maker = "near", "far"
	far.Mobs = []datapack.Mob{{NPCID: huntToad, Level: 5, Count: 5, Combat: giantToad}}
	far.Monsters = far.Mobs
	r := newRig(t, squire6, 0, dp, near, far)
	r.p.Workshop = botclient.WorkshopPolicy{HuntMin: time.Hour, HuntMax: time.Hour, TownMin: time.Hour, TownMax: time.Hour, Reach: 8000}
	r.w.Recipes = botclient.RecipeBook{DwarvenKnown: true, CommonKnown: true, Dwarven: book}
	r.w.Skills[createItem] = botclient.KnownSkill{ID: createItem, Level: 1}
	r.hooks.WorkshopGear = func() map[int32]int64 { return map[int32]int64{huntPlate: 1} }
	return r
}

// TestHuntChainScrolls: a workshop's own hunt wants the recipe scroll of an intermediate its
// learned target lacks, two levels under the target and no deeper, at what the lack costs; the
// board's scroll hunt (HuntScrolls, every entry of which is posted) does not list it (#1593).
func TestHuntChainScrolls(t *testing.T) {
	scrolls := []int32{chainPartScroll, chainSubScroll, chainDeepScroll}
	for _, tt := range []struct {
		name string
		book []int32
		want map[int32]float64
	}{
		{name: "the part unknown: its scroll", book: []int32{huntPlateRcp}, want: map[int32]float64{chainPartScroll: 2000}},
		{name: "the part known: the sub's", book: []int32{huntPlateRcp, chainPartRcp}, want: map[int32]float64{chainSubScroll: 600}},
		{name: "two levels known: no third", book: []int32{huntPlateRcp, chainPartRcp, chainSubRcp}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := chainHuntRig(t, tt.book...)
			s := unpriced(r.spots())
			wants := s.HuntWants(at(0))
			for _, id := range scrolls {
				if got := wants[id]; got != tt.want[id]*r.p.Spots.HuntWeight {
					t.Errorf("scroll %d worth %v, want %v", id, got, tt.want[id])
				}
			}
			if _, ok := wants[huntPlateScroll]; ok {
				t.Errorf("scroll %d of a learned target hunted", huntPlateScroll)
			}
			for _, tg := range s.HuntScrolls() {
				if tg.Scroll != huntPlateScroll {
					t.Errorf("HuntScrolls holds scroll %d: it would be posted on the board", tg.Scroll)
				}
			}
		})
	}
}

// TestHuntChainScrollHeld: the spot whose monsters drop the intermediate's scroll is worth more for
// it, until the workshop carries or stores the scroll. Both are read after the shortfall is
// cached, which neither invalidates.
func TestHuntChainScrollHeld(t *testing.T) {
	for _, tt := range []struct {
		name string
		hold func(r *rig, s *Spots)
	}{
		{name: "carried", hold: func(r *rig, _ *Spots) {
			r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 900, TemplateID: chainPartScroll, Count: 1}}}, t0)
		}},
		{name: "stored", hold: func(r *rig, s *Spots) {
			r.hooks.Stored = func() []botclient.WarehouseRow {
				return []botclient.WarehouseRow{{TemplateID: chainPartScroll, Count: 1}}
			}
			s.hooks = r.hooks
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := chainHuntRig(t, huntPlateRcp)
			s := unpriced(r.spots())
			if far, plain := s.HuntValue(1, s.HuntWants(at(0))), s.HuntValue(1, nil); far <= plain {
				t.Fatalf("the far spot is worth %v with the scroll wanted, %v without", far, plain)
			}
			tt.hold(r, s)
			if _, ok := s.HuntWants(at(0))[chainPartScroll]; ok {
				t.Fatalf("scroll %d hunted while %s", chainPartScroll, tt.name)
			}
		})
	}
}
