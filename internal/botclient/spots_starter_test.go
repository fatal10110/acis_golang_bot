package botclient

import (
	"cmp"
	"math"
	"os"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// novice1 is a level 1 mystic in Training Gloves: the werewolves of
// wolfSpot outlast its melee by any margin.
var novice1 = squire{level: 1, pAtk: 4, pDef: 54, evasion: 30, accuracy: 30, atkSpd: 300, maxHP: 104}

// TestStarterClaim checks the starter spot of a mystic its row gives no
// nuke yet (#777): a level 1 to 6 orc mystic with no death penalty, which
// fits no spot by its melee, claims the spot of its level with the lowest
// monsters, never one above its band nor one it avoids, none before the
// server told it its penalty, and none once its deaths trip the breaker,
// whose own bound still prices its melee (#773).
// A mystic with a level 1 nuke, an orc mystic at 7, a fighter and a bot with
// a death penalty pick as before.
func TestStarterClaim(t *testing.T) {
	lv6, lv7 := penal6, penal6
	lv7.level = 7
	band1 := []datapack.Spot{wolfSpot("wolves 3", 1000, 3), wolfSpot("wolves 2", 3000, 2), wolfSpot("wolves 5", 2000, 5)}
	band6 := []datapack.Spot{wolfSpot("wolves 2", 1000, 2), wolfSpot("wolves 6", 2000, 6), wolfSpot("wolves 4", 3000, 4)}
	fill := func(i int) func(b *Brain) {
		return func(b *Brain) {
			for {
				if _, ok := b.cfg.Spots.ClaimN([]int{i}, 1); !ok {
					return
				}
			}
		}
	}
	tests := []struct {
		name    string
		class   int32
		role    Role // RoleDamage when unset
		self    squire
		dp      int32
		spots   []datapack.Spot
		edit    func(b *Brain)
		want    int // -1: none held
		earning bool
	}{
		{name: "orc mystic 1: the lowest monsters of its band", class: 49, self: novice1, spots: band1, want: 1},
		{name: "orc mystic 6: the lowest of its band", class: 49, self: lv6, spots: band6, want: 2},
		{
			name: "an avoided spot is passed over", class: 49, self: novice1, spots: band1,
			edit: func(b *Brain) { b.spot.avoid = map[int]time.Time{1: at(time.Hour)} }, want: 0,
		},
		{name: "a full spot: the next tier", class: 49, self: novice1, spots: band1, edit: fill(1), want: 0},
		{
			name: "every one full, no overflow: none", class: 49, self: novice1, spots: band1,
			edit: func(b *Brain) { fill(0)(b); fill(1)(b); b.persona.Spots.Overflow = false }, want: -1,
		},
		{name: "above its band: none", class: 49, self: novice1, spots: []datapack.Spot{wolfSpot("wolves 5", 1000, 5)}, want: -1},
		{
			name: "three deaths: the breaker bars what its stats do not clear", class: 49, self: novice1, spots: band1,
			edit: func(b *Brain) {
				for i := range 3 {
					b.spot.deaths = append(b.spot.deaths, deathMark{at: at(time.Duration(i-3) * time.Minute), npc: 99999})
				}
			},
			want: -1,
		},
		{name: "orc mystic 7, Chill Flame: as before, none", class: 49, self: lv7, spots: band6, want: -1},
		{name: "human mystic 1, Wind Strike: as before, none", class: 10, self: novice1, spots: band1, want: -1},
		{name: "elven mystic 1, Wind Strike: as before, none", class: 25, self: novice1, spots: band1, want: -1},
		{name: "dark mystic 1, Wind Strike: as before, none", class: 38, self: novice1, spots: band1, want: -1},
		{name: "orc fighter 1: as before, none", class: 44, self: novice1, spots: band1, want: -1},
		// The band the orc mystic 6 row claims from: a healer profession's
		// row compiles no attack at any level, yet it is no pre-nuke mystic.
		{name: "bishop, damage: a profession, as before, none", class: 16, self: lv6, spots: band6, want: -1},
		{name: "bishop, support: a profession, as before, none", class: 16, role: RoleSupport, self: lv6, spots: band6, want: -1},
		{name: "shillien oracle, support: a profession, as before, none", class: 42, role: RoleSupport, self: lv6, spots: band6, want: -1},
		{
			// The zero Build prices no attack, so the model's pick stands:
			// spot 0, not the starter's lowest monsters (spot 1).
			name: "orc mystic 1, RoleNone: the zero Build, its pick as before", class: 49, self: novice1, spots: band1,
			edit: func(b *Brain) { b.persona.Role = RoleNone }, want: 0,
		},
		{
			name: "no EtcStatusUpdate yet: its penalty unknown, none", class: 49, self: novice1, spots: band1,
			edit: func(b *Brain) { b.world.Self.deathPenaltyKnown = false }, want: -1,
		},
		{name: "death penalty: the earning mode's step 2", class: 49, self: novice1, dp: 1, spots: band1, want: 1, earning: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newEarnBrain(t, tt.self, tt.dp, nil, tt.spots...)
			b.world.Self.ClassID = tt.class
			b.persona.Role = cmp.Or(tt.role, RoleDamage)
			if tt.edit != nil {
				tt.edit(b)
			}
			b.decide(at(time.Second))
			v := &b.spot
			if tt.want < 0 {
				if v.farming() {
					t.Fatalf("spot %d held %v beside %v, want none", v.idx, v.held, v.beside)
				}
				return
			}
			if !v.held || v.idx != tt.want || v.earning != tt.earning {
				t.Fatalf("spot %d held %v earning %v, want %d earning %v", v.idx, v.held, v.earning, tt.want, tt.earning)
			}
		})
	}
}

// TestStarterFarms checks a level 1 orc mystic farms the starter spot it
// claimed: rule farm attacks its monster.
func TestStarterFarms(t *testing.T) {
	b := newEarnBrain(t, novice1, 0, nil, wolfSpot("wolves 2", 2000, 2))
	b.world.Self.ClassID = 49
	b.persona.Role = RoleDamage
	b.decide(at(time.Second))
	if !b.spot.held || b.spot.earning {
		t.Fatalf("spot held %v earning %v, want a starter spot", b.spot.held, b.spot.earning)
	}
	b.spot.arrived = true
	b.world.Self.move = StopAt(b.spot.at)
	b.world.Apply(NPCInfo{ObjectID: mob, NPCID: toadNPC + 1, Attackable: true, Pos: Point{X: b.spot.at.X + 300, Y: b.spot.at.Y, Z: b.spot.at.Z}}, at(time.Second))
	a, ok := b.ruleFarm(at(2 * time.Second))
	if !ok || a.object != mob {
		t.Fatalf("ruleFarm = %v (action %d on %#x), want the werewolf", ok, a.kind, a.object)
	}
}

// TestStarterShipped replays #777 on the real datapack: a level 1 to 4 orc
// mystic with no death penalty in hz30Worn by Orc Village (hz30At), whose
// row starts its nukes at 7, fits no spot by its melee (at 5 the level 1-3
// spots fit it by the model) and claims a starter spot of its level, the
// level 2 one, where rule farm attacks the spot's monster; once three
// deaths trip the breaker it claims none (#773). At 7 it knows Chill Flame
// and is priced as before. The walk is the straight line, as no navigation is
// loaded.
func TestStarterShipped(t *testing.T) {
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
	travel := NewTravelMap(dp, DefaultSupplyConfig())
	now := at(time.Second)
	newMystic := func(level int32) *Brain {
		b := newSpotBrain(t, level, spots...)
		b.cfg.Travel = travel
		b.persona.Role = RoleDamage
		b.world.Self.ClassID = 49
		breakShipped(t, b, dp, 0)
		b.world.Apply(EtcStatusUpdate{}, t0)
		b.world.Apply(ItemList{Items: []Item{adenaStack(1000)}}, t0)
		b.world.Skills = map[int32]KnownSkill{}
		for _, st := range b.build().Kit.Rotation {
			b.world.Skills[st.Skill] = KnownSkill{ID: st.Skill, Level: 1}
		}
		b.world.Self.move = StopAt(hz30At)
		return b
	}
	// starterCands are the spots in Wander that fit b by its level alone
	// (starterFits), after checking none fits by the model.
	starterCands := func(b *Brain) []spotCand {
		var cands []spotCand
		for i := range b.cfg.Spots.spots {
			sp := &b.cfg.Spots.spots[i]
			line := math.Sqrt(float64(horizontal2(hz30At, Point{X: sp.Center.X, Y: sp.Center.Y})))
			if line > float64(b.persona.Spots.Wander) {
				continue
			}
			if b.spotFits(sp, now) || b.lowerFits(sp, now) {
				t.Fatalf("level %d: %s fits by the model", b.world.Self.Level, sp.Maker)
			}
			if b.starterFits(sp, now) {
				cands = append(cands, spotCand{i: i, d: line, line: line, at: Point{X: sp.Center.X, Y: sp.Center.Y, Z: sp.Z}})
			}
		}
		return cands
	}
	for level := int32(1); level <= 4; level++ {
		b := newMystic(level)
		if !b.starterMode() {
			t.Fatalf("level %d: not looking for a starter spot", level)
		}
		if !b.takeStarter(starterCands(b)) {
			t.Fatalf("level %d: no starter spot", level)
		}
		sp := &b.cfg.Spots.spots[b.spot.idx]
		t.Logf("level %d: starter spot %s (levels %d-%d)", level, sp.Maker, sp.MinLevel, sp.MaxLevel)
		b.spot.arrived = true
		b.world.Self.move = StopAt(b.spot.at)
		b.world.Apply(NPCInfo{ObjectID: mob, NPCID: sp.Monsters[0].NPCID, Attackable: true, Pos: Point{X: b.spot.at.X + 300, Y: b.spot.at.Y, Z: b.spot.at.Z}}, now)
		if a, ok := b.ruleFarm(now.Add(time.Second)); !ok || a.object != mob {
			t.Fatalf("level %d: ruleFarm = %v (action %d on %#x), want the spot's monster", level, ok, a.kind, a.object)
		}
	}

	b := newMystic(1)
	for i := range 3 {
		b.spot.deaths = append(b.spot.deaths, deathMark{at: at(time.Duration(i-3) * time.Minute), npc: 99999})
	}
	if cands := starterCands(b); len(cands) != 0 {
		t.Fatalf("after three deaths: %d starter spots, want none", len(cands))
	}

	if b := newMystic(7); b.starterMode() {
		t.Fatal("level 7, Chill Flame known: looking for a starter spot")
	}
}

// TestStarterLeavesBeside checks a pre-nuke orc mystic farming beside a full
// spot gives that count back when it claims a starter spot, as claimLower
// and claimEarn do: the registry counts it beside no spot after.
func TestStarterLeavesBeside(t *testing.T) {
	b := newEarnBrain(t, novice1, 0, nil, wolfSpot("wolves 3", 1000, 3), wolfSpot("wolves 2", 3000, 2))
	b.world.Self.ClassID = 49
	b.persona.Role = RoleDamage
	r, v := b.cfg.Spots, &b.spot
	if _, ok := r.FarmBesideN([]int{0}, 1); !ok {
		t.Fatal("farmBesideN: no spot")
	}
	v.idx, v.beside, v.weight = 0, true, 1
	now := at(time.Second)
	here, ok := b.locate(b.standing(now))
	if !ok {
		t.Fatal("locate: the bot stands off the graph")
	}
	if !b.claimStarter(here, now) {
		t.Fatal("claimStarter = false, want a starter spot")
	}
	if !v.held || v.beside || v.idx != 1 {
		t.Fatalf("spot %d held %v beside %v, want spot 1 held", v.idx, v.held, v.beside)
	}
	if n := r.Beside(0); n != 0 {
		t.Fatalf("Beside(0) = %d, want 0", n)
	}
}
