package botclient

import (
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The spot value fixture's templates: a toad dropping ore (valueOreMob),
// one dropping gems (valueGemMob) and one spoiled for gems (valueSpoilMob),
// and its gem, priced 4,000 adena (a merchant pays 2,000).
const (
	valueOreMob         = toadNPC + 10
	valueGemMob         = toadNPC + 11
	valueSpoilMob       = toadNPC + 12
	valueGem      int32 = 1880
)

// valueSpots are three spots of five level 5 toads: the ore toads near at
// 1,000, the spoiled gem toads at 3,000, the gem dropping toads at 5,000.
func valueSpots() []datapack.Spot {
	spot := func(name string, x int32, npc int32) datapack.Spot {
		s := earnSpot(name, x)
		s.Mobs = []datapack.Mob{{NPCID: npc, Level: 5, Count: 5, Combat: giantToad}}
		s.Monsters = s.Mobs
		return s
	}
	return []datapack.Spot{spot("ore", 1000, valueOreMob), spot("spoil", 3000, valueSpoilMob), spot("gem", 5000, valueGemMob)}
}

// valueNPCs are the fixture's templates: half the ore toads' kills drop
// one ore (75 adena sold, 37.5 a kill), half the gem toads' one gem (1,000 adena sold),
// and a spoiled toad gives three gems (6,000 adena sold).
func valueNPCs() map[int32]datapack.NPC {
	return map[int32]datapack.NPC{
		valueOreMob:   dropsOf(datapack.DropKindDrop, 50, wsOre, 100, 1, 1),
		valueGemMob:   dropsOf(datapack.DropKindDrop, 50, valueGem, 100, 1, 1),
		valueSpoilMob: dropsOf(datapack.DropKindSpoil, 100, valueGem, 100, 3, 3),
	}
}

// newValueBrain is a level 6 squire at the origin picking from spots with
// no workshop, npcs its drop and spoil indexes, ore and the gem priced.
func newValueBrain(t *testing.T, npcs map[int32]datapack.NPC, spots ...datapack.Spot) *Brain {
	t.Helper()
	b := newSpotBrain(t, squire6.level, spots...)
	b.persona.Potions = []int32{lesserHealingPotion}
	setSquire(b, squire6, 0)
	m := b.cfg.Travel
	m.prices = map[int32]int32{wsOre: 150, valueGem: 4000}
	m.killValues, m.spoilValues, m.drops = indexKillValues(npcs, m.prices), indexSpoilValues(npcs, m.prices), indexDrops(npcs)
	return b
}

// TestSpotValue checks the spot value every farmer ranks the spots that
// fit by before the walk (#980): the adena an hour of a kill's DROP and
// CURRENCY worth (killValues), and for a bot that spoils its SPOIL worth
// (spoilValues) by the chance its Spoil casts land (spoilKill), cut by the
// level penalty, times the kills an hour, by HuntWeight; a wanted item
// counts once, at the higher of its worth and its sell price. The level 40
// bot takes a tenth of the level 5 toads' drops (dropShare).
func TestSpotValue(t *testing.T) {
	tests := []struct {
		name    string
		spoiler bool
		edit    func(b *Brain)
		drop    [3]float64 // a kill's DROP worth by HuntWeight, before dropShare
		spoil   [3]float64 // a spoiled kill's SPOIL worth by HuntWeight, before dropShare and spoilKill
		order   []int
	}{
		{name: "no spoil: the gem drops ahead of the nearer ore", drop: [3]float64{37.5, 0, 1000}, order: []int{2, 0, 1}},
		{name: "a spoiler: the spoiled gems first", spoiler: true, drop: [3]float64{37.5, 0, 1000}, spoil: [3]float64{1: 6000}, order: []int{1, 2, 0}},
		{name: "HuntWeight 2: the same order, worth twice", edit: func(b *Brain) { b.persona.Spots.HuntWeight = 2 }, drop: [3]float64{75, 0, 2000}, order: []int{2, 0, 1}},
		{name: "HuntWeight 0: the walk", spoiler: true, edit: func(b *Brain) { b.persona.Spots.HuntWeight = 0 }, order: []int{0, 1, 2}},
		{name: "a project's gem: at its worth, not its sell price on top", edit: func(b *Brain) {
			b.proj.hunt = map[int32]bool{valueGem: true}
		}, drop: [3]float64{37.5, 0, 0.5 * 2 * 4000}, order: []int{2, 0, 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newValueBrain(t, valueNPCs(), valueSpots()...)
			b.world.Self.Level = 40
			if tt.spoiler {
				b.world.Self.ClassID = DwarvenFighter.ID
				b.world.Skills[SkillSpoil] = KnownSkill{ID: SkillSpoil, Level: 1}
				b.world.Skills[SkillSweeper] = KnownSkill{ID: SkillSweeper, Level: 1}
			}
			if tt.edit != nil {
				tt.edit(b)
			}
			cast, spoils := b.spoilsKills()
			if spoils != tt.spoiler {
				t.Fatalf("spoilsKills = %v, want %v", spoils, tt.spoiler)
			}
			cands := make([]spotCand, len(b.cfg.Spots.spots))
			for i := range cands {
				d := float64(1000 + 2000*i)
				cands[i] = spotCand{i: i, d: d, line: d}
			}
			value := b.huntValues(cands)
			for i := range cands {
				kill, ok := b.killTime(&b.cfg.Spots.spots[i])
				if !ok {
					t.Fatalf("spot %d: no kill time", i)
				}
				exp := (tt.drop[i] + tt.spoil[i]*spoilKill(cast, 40, 5, kill)) * dropShare(40, 5) * 3600 / kill
				if math.Abs(value[i]-exp) > 1e-9*max(exp, 1) {
					t.Fatalf("spot %d value %v, want %v", i, value[i], exp)
				}
			}
			if order, _ := b.claimOrder(cands, at(0)); !slices.Equal(order, tt.order) {
				t.Fatalf("claim order %v, want %v", order, tt.order)
			}
		})
	}
}

// TestSpotValueClaim checks the value in a non-spoiling farmer's pick
// (#980): of two level 5 toad spots that fit a level 6 squire, it claims
// the farther whose toads drop gems over the nearer whose toads drop ore,
// never a richer spot the model rejects, nor one beyond MaxTravel ahead of
// one within it.
func TestSpotValueClaim(t *testing.T) {
	gemSpot := func(x int32) datapack.Spot {
		s := earnSpot("gem", x)
		s.Mobs = []datapack.Mob{{NPCID: valueGemMob, Level: 5, Count: 5, Combat: giantToad}}
		s.Monsters = s.Mobs
		return s
	}
	ore := earnSpot("ore", 1000)
	ore.Mobs = []datapack.Mob{{NPCID: valueOreMob, Level: 5, Count: 5, Combat: giantToad}}
	ore.Monsters = ore.Mobs
	wolves := wolfSpot("wolves", 3000, 6)
	wolves.Mobs[0].NPCID = valueGemMob
	wolves.Monsters = wolves.Mobs
	tests := []struct {
		name  string
		spots []datapack.Spot
		edit  func(b *Brain)
		want  int
	}{
		{name: "the gems: the farther", spots: []datapack.Spot{ore, gemSpot(3000)}, want: 1},
		{name: "the model rejects the gem spot: the nearer", spots: []datapack.Spot{ore, wolves}, want: 0},
		{name: "the gem spot beyond MaxTravel: the nearer", spots: []datapack.Spot{ore, gemSpot(3000)}, edit: func(b *Brain) {
			b.persona.Spots.MaxTravel = 2000
		}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newValueBrain(t, valueNPCs(), tt.spots...)
			if tt.edit != nil {
				tt.edit(b)
			}
			b.pickSpot(at(time.Second))
			if v := &b.spot; !v.held || v.idx != tt.want {
				t.Fatalf("spot %d held %v, want %d", v.idx, v.held, tt.want)
			}
		})
	}
}

// TestSpotWorthCache checks that a spot is priced once a level
// (spotWorth): the cache answers until the bot's level changes.
func TestSpotWorthCache(t *testing.T) {
	b := newValueBrain(t, valueNPCs(), valueSpots()...)
	if w := b.spotWorth(2); w.drop != 1000 || w.n != 5 {
		t.Fatalf("gem spot worth %+v, want drop 1000 of 5", w)
	}
	b.cfg.Travel.killValues = nil
	if w := b.spotWorth(2); w.drop != 1000 {
		t.Fatalf("cached gem spot worth %+v, want drop 1000", w)
	}
	b.world.Self.Level = 40
	if w := b.spotWorth(2); w.drop != 0 {
		t.Fatalf("gem spot worth %+v at a new level, want the index again", w)
	}
}

// scavengerWorn is the shipped test's D-grade gear: Big Hammer and the
// Brigandine armor.
var scavengerWorn = []int32{89, 352, 2378, 2411, 2425, 2449}

// TestSpotValueShipped checks a level 36 Scavenger's spot value against the
// real datapack (#980): of the spots that fit it by level and model, it
// finds two where the one whose drops alone earn less earns more with its
// SPOIL tables, and ranks that one first, ahead of the other, which it
// ranks first without Sweeper. The model's stats are the class's at
// level 36 in D-grade gear (scavengerWorn); it knows its rotation and the highest Spoil its
// level reaches.
func TestSpotValueShipped(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatal(err)
	}
	spots, err := shippedSpots()
	if err != nil {
		t.Fatal(err)
	}
	b := newSpotBrain(t, 36, spots...)
	b.cfg.Travel = NewTravelMap(dp, DefaultSupplyConfig())
	b.persona.Role = RoleDamage
	s := &b.world.Self
	s.ClassID = classScavenger
	var worn []datapack.Item
	for _, id := range scavengerWorn {
		if it, ok := dp.Items[id]; ok {
			worn = append(worn, it)
		}
	}
	p := charmodel.Model(charmodel.Build{Class: dp.Classes[classScavenger], Level: 36, Worn: worn, Expertise: int(expertiseGrade(36))})
	s.MaxHP, s.HP, s.MaxMP, s.MP = int32(p.MaxHP), int32(p.MaxHP), int32(p.MaxMP), int32(p.MaxMP)
	s.PAtk, s.MAtk, s.PAtkSpd, s.CastSpd = int32(p.PAtk), int32(p.MAtk), int32(p.PAtkSpd), int32(p.MAtkSpd)
	s.PDef, s.MDef, s.Accuracy, s.Evasion, s.Critical = int32(p.PDef), int32(p.MDef), int32(p.Accuracy), int32(p.Evasion), int32(p.Critical)
	s.RunSpeed = int32(p.RunSpeed)
	b.world.Skills = map[int32]KnownSkill{SkillSweeper: {ID: SkillSweeper, Level: 1}}
	for _, st := range b.build().Kit.Rotation {
		b.world.Skills[st.Skill] = KnownSkill{ID: st.Skill, Level: 1}
	}
	spoil := 1
	for ref, sk := range dp.Skills {
		if ref.ID == SkillSpoil && sk.MagicLevel <= 36 && int(ref.Level) > spoil {
			spoil = int(ref.Level)
		}
	}
	b.world.Skills[SkillSpoil] = KnownSkill{ID: SkillSpoil, Level: int32(spoil)}
	cast, ok := b.spoilsKills()
	if !ok {
		t.Fatal("the Scavenger does not spoil")
	}
	now := at(time.Second)
	var cands []spotCand
	for i := range b.cfg.Spots.spots {
		if sp := &b.cfg.Spots.spots[i]; b.spotFitsBand(sp, 36, 36, now) {
			cands = append(cands, spotCand{i: i})
		}
	}
	t.Logf("%d spots fit; Spoil %d (magic level %d)", len(cands), spoil, cast.magic)
	value := b.huntValues(cands)
	drop := make(map[int]float64)
	for _, c := range cands {
		if kill, ok := b.killTime(&b.cfg.Spots.spots[c.i]); ok {
			drop[c.i] = b.spotWorth(c.i).drop * 3600 / kill
		}
	}
	// The pair: x earns more by its drops, y more with its spoils, by the
	// widest margin.
	x, y, best := -1, -1, 0.0
	for _, a := range cands {
		for _, c := range cands {
			if drop[a.i] > drop[c.i] && value[c.i] > value[a.i] && drop[c.i] > 0 {
				if m := value[c.i] - value[a.i]; m > best {
					x, y, best = a.i, c.i, m
				}
			}
		}
	}
	if x < 0 {
		t.Fatal("no two fitting spots where the spoils turn the order")
	}
	for _, i := range []int{x, y} {
		sp := &b.cfg.Spots.spots[i]
		t.Logf("%s (levels %d-%d): drops %.0f adena an hour, with spoils %.0f", sp.Maker, sp.MinLevel, sp.MaxLevel, drop[i], value[i])
	}
	// y the farther: the walk alone would claim x.
	pair := func() []spotCand { return []spotCand{{i: y, d: 2000, line: 2000}, {i: x, d: 1000, line: 1000}} }
	if order, _ := b.claimOrder(pair(), at(0)); order[0] != y {
		t.Fatalf("a spoiler's claim order %v, want %d first", order, y)
	}
	delete(b.world.Skills, SkillSweeper)
	if order, _ := b.claimOrder(pair(), at(0)); order[0] != x {
		t.Fatalf("without Sweeper the claim order %v, want %d first", order, x)
	}
}
