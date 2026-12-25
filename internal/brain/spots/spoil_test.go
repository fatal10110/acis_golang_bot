package spots

import (
	"math"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// spoilerRig makes the rig a level 40 Dwarven Fighter that knows Spoil and
// Sweeper: it spoils the monsters it fights (spoilsKills).
func spoilerRig(r *rig) {
	r.w.Self.Level, r.w.Self.ClassID = 40, botclient.DwarvenFighter.ID
	r.w.Skills[botclient.SkillSpoil] = botclient.KnownSkill{ID: botclient.SkillSpoil, Level: 1}
	r.w.Skills[botclient.SkillSweeper] = botclient.KnownSkill{ID: botclient.SkillSweeper, Level: 1}
}

// TestHuntValueSpoiler checks the spot value by its exact terms, the old
// brain's TestSpotValue (#980): the adena an hour of a kill's DROP and CURRENCY
// worth, and for a bot that spoils its SPOIL worth by the chance its Spoil casts
// land (spoilKill), cut by the level penalty, times the kills an hour, by
// HuntWeight; a wanted item counts once, at the higher of its worth and its sell
// price. The level 40 bot takes a tenth of the level 5 toads' drops (dropShare).
func TestHuntValueSpoiler(t *testing.T) {
	for _, tt := range []struct {
		name    string
		spoiler bool
		edit    func(r *rig)
		want    map[int32]float64
		drop    [3]float64 // a kill's DROP worth by HuntWeight, before dropShare
		spoil   [3]float64 // a spoiled kill's SPOIL worth by HuntWeight, before dropShare and spoilKill
	}{
		{name: "no spoil: the gem drops ahead of the nearer ore", drop: [3]float64{37.5, 0, 1000}},
		{name: "a spoiler: the spoiled gems first", spoiler: true, drop: [3]float64{37.5, 0, 1000}, spoil: [3]float64{1: 6000}},
		{name: "HuntWeight 2: worth twice", edit: func(r *rig) { r.p.Spots.HuntWeight = 2 }, drop: [3]float64{75, 0, 2000}},
		{name: "HuntWeight 0: the walk", spoiler: true, edit: func(r *rig) { r.p.Spots.HuntWeight = 0 }},
		{name: "a project's gem: at its worth, not its sell price on top", edit: func(r *rig) {
			r.p.Spots.ProjectHuntWeight = 2
			r.hooks.ProjectHunt = func() map[int32]bool { return map[int32]bool{valueGem: true} }
		}, drop: [3]float64{37.5, 0, 0.5 * 2 * 4000}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := valueRig(t)
			spoilerRig(r)
			if !tt.spoiler {
				r.w.Self.ClassID = 0
			}
			if tt.edit != nil {
				tt.edit(r)
			}
			s := unpriced(r.spots())
			cast, spoils := s.spoilsKills()
			if spoils != tt.spoiler {
				t.Fatalf("spoilsKills = %v, want %v", spoils, tt.spoiler)
			}
			cands := toadCands()
			value := s.HuntValues(cands, at(0))
			for i := range cands {
				kill, ok := s.killTime(s.spotAt(i))
				if !ok {
					t.Fatalf("spot %d: no kill time", i)
				}
				exp := (tt.drop[i] + tt.spoil[i]*spoilKill(cast, 40, 5, kill)) * dropShare(40, 5) * 3600 / kill
				if math.Abs(value[i]-exp) > 1e-9*max(exp, 1) {
					t.Fatalf("spot %d value %v, want %v", i, value[i], exp)
				}
			}
		})
	}
}

// The level 40 hunt's fixture (#901): a C-grade target at Create Item 4, its
// recipe and scroll, and the templates of the drop and spoil sources.
const (
	huntCProduct int32 = 9151
	huntCRcp     int32 = 9152
	huntCScroll  int32 = 9153
	huntDropMob        = toadNPC + 3
	huntSpoilMob       = toadNPC + 4
)

// huntCRig is a level 40 workshop with Create Item 4 and an empty book, its one
// target the C-grade product, whose scroll drops at 0.03 % a kill from
// huntDropMob and is spoiled at 0.1 % from huntSpoilMob, on three spots of the
// level 5 toads (their combat is what the model judges a kill by): no source
// near, the drop and the spoil source farther; spoiler makes it a Dwarven
// Fighter that knows Spoil and Sweeper.
func huntCRig(t *testing.T, spoiler bool) *rig {
	t.Helper()
	recipes := map[int32]datapack.Recipe{huntCRcp: {
		ID: huntCRcp, ScrollID: huntCScroll, Level: 4, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: huntOre, Count: 2}}, Product: datapack.Ingredient{ItemID: huntCProduct, Count: 1},
	}}
	dp := &datapack.Datapack{
		Recipes: recipes,
		Prices:  map[int32]int32{huntCProduct: 1_000_000, huntOre: 300},
		NPCs: map[int32]datapack.NPC{
			huntDropMob:  dropsOf(datapack.DropKindDrop, 100, huntCScroll, 0.03, 1, 1),
			huntSpoilMob: dropsOf(datapack.DropKindSpoil, 100, huntCScroll, 0.1, 1, 1),
		},
	}
	spot := func(name string, x int32, npc int32) datapack.Spot {
		s := tiToads27
		s.Maker, s.Center, s.MaximumNPCs = name, datapack.Point{X: x}, 6
		s.Mobs = []datapack.Mob{{NPCID: npc, Level: 5, Count: 5, Combat: giantToad}}
		s.Monsters = s.Mobs
		return s
	}
	r := newRig(t, squire6, 0, dp, spot("near", 1000, toadNPC), spot("drop", 3000, huntDropMob), spot("spoil", 5000, huntSpoilMob))
	r.p.Workshop = botclient.WorkshopPolicy{HuntMin: 1, HuntMax: 1, TownMin: 1, TownMax: 1, Reach: 8000}
	r.w.Recipes = botclient.RecipeBook{DwarvenKnown: true, CommonKnown: true}
	r.w.Self.Level = 40
	r.w.Skills[createItem] = botclient.KnownSkill{ID: createItem, Level: 4}
	r.hooks.WorkshopGear = func() map[int32]int64 { return map[int32]int64{huntCProduct: 1} }
	if spoiler {
		spoilerRig(r)
	}
	return r
}

// TestHuntScrollEV checks the level 40 workshop's hunt over its C target's scroll
// (#901): each spot's value is the scroll's expected count a kill (category x
// drop chance, a SPOIL category's for a bot that spoils by the chance its Spoil
// casts of the fight land, spoilKill) cut by the level penalty times its worth,
// times the kills an hour. A bot that does not spoil gains nothing from the spoil
// source.
func TestHuntScrollEV(t *testing.T) {
	for _, tt := range []struct {
		name    string
		spoiler bool
		each    [3]float64 // a drop's count a kill; a spoil's before spoilKill
		spoil   [3]bool
	}{
		{name: "no spoil", each: [3]float64{0, 0.0003, 0}},
		{name: "a spoiler", spoiler: true, each: [3]float64{0, 0.0003, 0.001}, spoil: [3]bool{2: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := huntCRig(t, tt.spoiler)
			s := unpriced(r.spots())
			cast, got := s.spoilsKills()
			if got != tt.spoiler {
				t.Fatalf("spoilsKills = %v, want %v", got, tt.spoiler)
			}
			want := s.HuntWants(at(0))
			worth := want[huntCScroll]
			if worth != float64(r.p.Spots.RecipeValueMax) {
				t.Fatalf("scroll worth %v, want RecipeValueMax %d", worth, r.p.Spots.RecipeValueMax)
			}
			hunt := s.HuntValues(toadCands(), at(0))
			for i, each := range tt.each {
				kill, ok := s.killTime(s.spotAt(i))
				if !ok {
					t.Fatalf("spot %d: no kill time", i)
				}
				if tt.spoil[i] {
					each *= spoilKill(cast, 40, 5, kill)
				}
				if exp := each * dropShare(40, 5) * worth * 3600 / kill; math.Abs(hunt[i]-exp) > 1e-9*max(exp, 1) {
					t.Fatalf("spot %d hunt value %v, want %v", i, hunt[i], exp)
				}
			}
		})
	}
}
