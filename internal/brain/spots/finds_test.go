package spots

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The Ivory Tower's merchant without a spawn, and a spawned one.
const (
	findsCat    int32 = 31075
	findsGrocer int32 = 30001
)

// sells adds npc's buylist of item to dp, and its spawn when spawned.
func sells(dp *datapack.Datapack, npc, item int32, spawned bool) {
	dp.BuyLists = append(dp.BuyLists, datapack.BuyList{ID: npc, NPCID: npc, Products: []datapack.Product{{ItemID: item, Price: dp.Prices[item]}}})
	dp.NPCs[npc] = datapack.NPC{ID: npc, Type: "Merchant"}
	if spawned {
		dp.Spawnlist = &datapack.Spawnlist{Makers: []*datapack.Maker{{Spawns: []datapack.Spawn{{NPCID: npc, Positions: []datapack.Position{{X: 100}}}}}}}
	}
}

// TestHuntFoundOnly holds a workshop's hunt of a material only the unspawned Sales Cat's list
// names (#1640): wanted, and a hunt target of its status, as one no list names while a monster
// drops it; not when none does, nor when a spawned merchant sells it.
func TestHuntFoundOnly(t *testing.T) {
	cat := func(dp *datapack.Datapack) { sells(dp, findsCat, huntOre, false) }
	barren := func(dp *datapack.Datapack) { dp.NPCs[huntToad] = datapack.NPC{ID: huntToad, Type: "Monster"} }
	for _, tt := range []struct {
		name   string
		mods   []func(*datapack.Datapack)
		wanted bool
	}{
		{name: "found only", mods: []func(*datapack.Datapack){cat}, wanted: true},
		{name: "no monster gives it", mods: []func(*datapack.Datapack){cat, barren}},
		{name: "a spawned merchant sells it too", mods: []func(*datapack.Datapack){cat, func(dp *datapack.Datapack) { sells(dp, findsGrocer, huntOre, true) }}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := huntRig(t, false, tt.mods...)
			s := r.spots()
			got, ok := s.HuntWants(at(0))[huntOre]
			if exp := 300 * r.p.Spots.HuntWeight; ok != tt.wanted || ok && got != exp {
				t.Errorf("ore wanted %v at %v, want %v at %v", ok, got, tt.wanted, exp)
			}
			ids, _ := s.HuntTargets(at(0))
			if slices.Contains(ids, huntOre) != tt.wanted {
				t.Errorf("hunt targets %v, want the ore in them %v", ids, tt.wanted)
			}
		})
	}
}

// The base material's want against the level band: its template, one worth a lot, and the
// monsters of the two spots.
const (
	bandOre    int32 = huntOre
	bandGem    int32 = 1880
	bandGoodID       = toadNPC + 21
	bandOreID        = toadNPC + 22
)

// bandBot is the squire of level 14 on the navigation, picking between the spot "good", whose
// monsters of level good drop 400-adena gems, and the spot "ore", whose monsters of level ore
// drop the found-only material, 2,000 adena, at chance percent of kills. The want is a
// workshop's shortfall, or a recipe project's (weight 2); with spawned, a spawned merchant
// sells the material, so there is none.
func bandBot(t *testing.T, good, ore int, chance float64, project, spawned bool) *Spots {
	t.Helper()
	dp := &datapack.Datapack{
		NPCs: map[int32]datapack.NPC{
			bandGoodID: dropsOf(datapack.DropKindDrop, 100, bandGem, 100, 1, 1),
			bandOreID:  dropsOf(datapack.DropKindDrop, 100, bandOre, chance, 1, 1),
		},
		Prices: map[int32]int32{bandGem: 400, bandOre: 2000},
		Recipes: map[int32]datapack.Recipe{huntPlateRcp: {
			ID: huntPlateRcp, ScrollID: huntPlateScroll, Level: 1, SuccessRate: 100, Dwarven: true,
			Materials: []datapack.Ingredient{{ItemID: bandOre, Count: 2}}, Product: datapack.Ingredient{ItemID: huntPlate, Count: 1},
		}},
	}
	sells(dp, findsCat, bandOre, false)
	if spawned {
		sells(dp, findsGrocer, bandOre, true)
	}
	a, b := paySpot("good", 2000, good, 6), paySpot("ore", 3000, ore, 6)
	a.Mobs = []datapack.Mob{{NPCID: bandGoodID, Level: good, Count: 5, Combat: a.Mobs[0].Combat}}
	b.Mobs = []datapack.Mob{{NPCID: bandOreID, Level: ore, Count: 5, Combat: b.Mobs[0].Combat}}
	a.Monsters, b.Monsters = a.Mobs, b.Mobs
	s := payBotOn(t, dp, func(r *rig) {
		if project {
			r.hooks.ProjectHunt = func() map[int32]bool { return map[int32]bool{bandOre: true} }
			return
		}
		r.p.Workshop = botclient.WorkshopPolicy{TownMax: 1, Reach: 8000}
		r.w.Recipes = botclient.RecipeBook{DwarvenKnown: true, CommonKnown: true, Dwarven: []int32{huntPlateRcp}}
		r.w.Skills[createItem] = botclient.KnownSkill{ID: createItem, Level: 1}
		r.hooks.WorkshopGear = func() map[int32]int64 { return map[int32]int64{huntPlate: 1} }
	}, a, b)
	return unpriced(s)
}

// picked is the maker of the spot bandBot picks, and the hunt values of its good and ore spots.
func picked(t *testing.T, s *Spots) (maker string, good, ore float64) {
	t.Helper()
	values := s.HuntValues([]Cand{{I: 0}, {I: 1}}, at(0))
	s.pickSpot(at(0))
	if !s.Farm().Held {
		t.Fatal("no spot picked")
	}
	return s.spotAt(s.Farm().Spot).Maker, values[0], values[1]
}

// TestBaseWantKeepsTheLevelBand holds that a base material's want does not move the bot to a
// worse level band (#1640): with a spot of its level, a lower spot is not claimed whatever the
// want adds to its value, since a claim ranks only the spots that fit its level.
func TestBaseWantKeepsTheLevelBand(t *testing.T) {
	for _, tt := range []struct {
		name    string
		project bool
	}{{name: "a workshop's shortfall"}, {name: "a recipe project's", project: true}} {
		t.Run(tt.name, func(t *testing.T) {
			s := bandBot(t, 13, 6, 100, tt.project, false)
			if _, ok := s.HuntWants(at(0))[bandOre]; !ok {
				t.Fatal("the material is not wanted")
			}
			maker, good, ore := picked(t, s)
			if ore <= good {
				t.Fatalf("the lower spot is worth %v and the level's %v: the want must make it the richer one", ore, good)
			}
			if maker != "good" {
				t.Errorf("picked %s, want the spot of the bot's level", maker)
			}
		})
	}
}

// TestBaseWantInTheLowerFallback holds what bounds a base material's want when no spot of the
// bot's level fits and the fallback ranks the lower spots by worth (claimLower, #1572): the want
// adds the units a kill it expects, at its worth above the sell price, so one material in a
// thousand kills does not outweigh a better spot, where one in four does.
func TestBaseWantInTheLowerFallback(t *testing.T) {
	for _, tt := range []struct {
		name    string
		chance  float64
		spawned bool
		want    string
	}{
		{name: "one in a thousand kills", chance: 0.1, want: "good"},
		{name: "one in four kills: the want counts", chance: 25, want: "ore"},
		{name: "one in four, a spawned merchant's: no want", chance: 25, spawned: true, want: "good"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := bandBot(t, 8, 6, tt.chance, false, tt.spawned)
			if _, ok := s.HuntWants(at(0))[bandOre]; ok == tt.spawned {
				t.Fatalf("the material wanted %v, want %v", ok, !tt.spawned)
			}
			maker, good, ore := picked(t, s)
			if maker != tt.want {
				t.Errorf("picked %s (good worth %v, ore %v), want %s", maker, good, ore, tt.want)
			}
		})
	}
}
