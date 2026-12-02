package botclient

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The level 40 hunt's fixture (#901): a C-grade target at Create Item 4,
// its recipe and scroll, and the templates of the drop and spoil sources.
const (
	huntCProduct int32 = 9151
	huntCRcp     int32 = 9152
	huntCScroll  int32 = 9153
	huntDropMob        = toadNPC + 3
	huntSpoilMob       = toadNPC + 4
)

// huntCSpots are three spots of the level 5 toads (their combat is what the
// model judges a kill by; a level 40 killer takes 10 % of their drops,
// dropShare): no source near at 1,000, the scroll's 0.03 % drop at 3,000,
// its 0.1 % spoil at 5,000.
func huntCSpots() []datapack.Spot {
	spot := func(name string, x int32, npc int32) datapack.Spot {
		s := earnSpot(name, x)
		s.Mobs = []datapack.Mob{{NPCID: npc, Level: 5, Count: 5, Combat: giantToad}}
		s.Monsters = s.Mobs
		return s
	}
	return []datapack.Spot{spot("near", 1000, toadNPC), spot("drop", 3000, huntDropMob), spot("spoil", 5000, huntSpoilMob)}
}

// newHuntCBrain is newHuntBrain at level 40 with Create Item 4 and an empty
// book, its one target the C-grade product, whose scroll drops at 0.03 %
// a kill from huntDropMob and is spoiled at 0.1 % from huntSpoilMob;
// spoiler makes it a Dwarven Fighter that knows Spoil and Sweeper.
func newHuntCBrain(t *testing.T, spoiler bool) *Brain {
	t.Helper()
	npcs := map[int32]datapack.NPC{
		huntDropMob:  dropsOf(datapack.DropKindDrop, 100, huntCScroll, 0.03, 1, 1),
		huntSpoilMob: dropsOf(datapack.DropKindSpoil, 100, huntCScroll, 0.1, 1, 1),
	}
	b := newHuntBrain(t, npcs, huntCSpots()...)
	recipes := map[int32]datapack.Recipe{huntCRcp: {
		ID: huntCRcp, ScrollID: huntCScroll, Level: 4, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: huntCProduct, Count: 1},
	}}
	m := b.cfg.Travel
	m.recipes, m.craftItems = recipes, indexCraftItems(recipes)
	m.gear = map[int32]gearItem{huntCProduct: {}}
	m.prices[huntCProduct] = 1_000_000
	b.world.Self.Level = 40
	b.world.Skills[skillCreateItem] = KnownSkill{ID: skillCreateItem, Level: 4}
	if spoiler {
		b.world.Self.ClassID = DwarvenFighter.ID
		b.world.Skills[skillSpoil] = KnownSkill{ID: skillSpoil, Level: 1}
		b.world.Skills[skillSweeper] = KnownSkill{ID: skillSweeper, Level: 1}
	}
	return b
}

// TestHuntScrollEV checks the level 40 workshop's hunt over its C target's
// scroll (#901): each spot's value is the scroll's expected count a kill
// (category x drop chance, a SPOIL category's for a bot that spoils by the
// chance its Spoil casts of the fight land, spoilKill) cut by the level penalty times its worth, times the kills an hour, and the spots are claimed in that
// order ahead of the walk's. A bot that does not spoil gains nothing from
// the spoil source, so the drop spot leads and the spoil spot falls back to
// its distance.
func TestHuntScrollEV(t *testing.T) {
	tests := []struct {
		name    string
		spoiler bool
		each    [3]float64 // a drop's count a kill; a spoil's before spoilKill
		spoil   [3]bool
		order   []int
	}{
		{name: "no spoil", each: [3]float64{0, 0.0003, 0}, order: []int{1, 0, 2}},
		{name: "a spoiler", spoiler: true, each: [3]float64{0, 0.0003, 0.001}, spoil: [3]bool{2: true}, order: []int{2, 1, 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newHuntCBrain(t, tt.spoiler)
			cast, got := b.spoilsKills()
			if got != tt.spoiler {
				t.Fatalf("spoilsKills = %v, want %v", got, tt.spoiler)
			}
			want := b.huntWants()
			worth := want[huntCScroll]
			if worth != float64(b.persona.Spots.RecipeValueMax) {
				t.Fatalf("scroll worth %v, want RecipeValueMax %d", worth, b.persona.Spots.RecipeValueMax)
			}
			cands := make([]spotCand, len(b.cfg.Spots.spots))
			for i := range cands {
				d := float64(1000 + 2000*i)
				cands[i] = spotCand{i: i, d: d, line: d}
			}
			hunt := b.huntValues(cands)
			for i, each := range tt.each {
				kill, ok := b.killTime(&b.cfg.Spots.spots[i])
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
			if order, _ := b.claimOrder(cands, at(0)); !slices.Equal(order, tt.order) {
				t.Fatalf("claim order %v, want %v", order, tt.order)
			}
		})
	}
}

// TestSpoilLands checks the Spoil cast's chance to land (server
// MagicSuccessRate): 99 % up to the cast's magic level plus its level
// dependency, then the resist grows 16.6 % a level to 99 %; a skill with no
// magic level lands at the bot's own. Spoil level 1 (magicLvl 10,
// lvlDepend 1) on an ogre of level 38 lands about one cast in three, on a
// level 45 monster one in a hundred.
func TestSpoilLands(t *testing.T) {
	tests := []struct {
		magic, depend, killer, mob int
		want                       float64
	}{
		{magic: 10, depend: 1, killer: 40, mob: 11, want: 0.99},
		{magic: 10, depend: 1, killer: 40, mob: 12, want: 1 - 1.166/100},
		{magic: 10, depend: 1, killer: 40, mob: 38, want: 1 - math.Pow(1.166, 27)/100},
		{magic: 10, depend: 1, killer: 40, mob: 45, want: 0.01},
		{magic: 0, depend: 0, killer: 40, mob: 40, want: 0.99},
		{magic: 0, depend: 0, killer: 40, mob: 41, want: 1 - 1.166/100},
	}
	for _, tt := range tests {
		if got := spoilLands(tt.magic, tt.depend, tt.killer, tt.mob); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("spoilLands(%d, %d, %d, %d) = %v, want %v", tt.magic, tt.depend, tt.killer, tt.mob, got, tt.want)
		}
	}
}

// TestSpoilKill checks the chance a kill ends spoiled (#901 review): the
// Spoil step casts at the fight's start and recasts a resisted Spoil at the
// skill's reuse while the monster lives, so a fight of kill seconds holds
// 1 + kill / reuse casts (rounded down), each landing at spoilLands. Spoil
// level 1 (reuse 10 s) on the level 38 ogre lands about 37 % a cast, about
// 60 % over a 15 s fight. A skill with no known reuse casts once.
func TestSpoilKill(t *testing.T) {
	spoil1 := spoilCast{magic: 10, depend: 1, reuse: 10 * time.Second}
	ogre := spoilLands(10, 1, 40, 38)
	tests := []struct {
		name string
		cast spoilCast
		mob  int
		kill float64
		want float64
	}{
		{name: "short fight one cast", cast: spoil1, mob: 38, kill: 9.9, want: ogre},
		{name: "two casts", cast: spoil1, mob: 38, kill: 15, want: 1 - math.Pow(1-ogre, 2)},
		{name: "three casts", cast: spoil1, mob: 38, kill: 20, want: 1 - math.Pow(1-ogre, 3)},
		{name: "no reuse known", cast: spoilCast{magic: 10, depend: 1}, mob: 38, kill: 60, want: ogre},
		{name: "low monster", cast: spoil1, mob: 11, kill: 15, want: 1 - math.Pow(0.01, 2)},
	}
	for _, tt := range tests {
		if got := spoilKill(tt.cast, 40, tt.mob, tt.kill); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%s: spoilKill = %v, want %v", tt.name, got, tt.want)
		}
	}
	if two := spoilKill(spoil1, 40, 38, 15); two < 0.59 || two > 0.61 {
		t.Errorf("ogre over a 15 s fight = %v, want about 0.60", two)
	}
}
