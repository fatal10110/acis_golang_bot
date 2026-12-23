package botclient

import (
	"math"
	"os"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Breaker test templates: one werewolf template per spot, so each spot's
// killer is its own, and a toad template no spot of the run spawns.
const (
	breakWolf3, breakWolf4, breakWolf5 = int32(30003), int32(30004), int32(30005)
	breakToad                          = toadNPC + 2
	breakKiller                        = int32(0x20000201)
	breakOther                         = int32(0x20000202)
)

// breakWolves is wolfSpot at x of level, its werewolves template npc.
func breakWolves(name string, x int32, level int, npc int32) datapack.Spot {
	s := wolfSpot(name, x, level)
	s.Mobs = []datapack.Mob{{NPCID: npc, Level: level, Count: 5, Combat: werewolfChieftain}}
	s.Monsters = s.Mobs
	return s
}

// TestDeathBars checks the repeated-death breaker's bar (#773) at 3 h, by
// the default persona's three deaths in two hours or one at death penalty 3:
// a bot it holds passes over the spots that spawn what killed it in the
// window and those its stats, the penalty in them, do not clear by its
// row's margin with every monster counted; a spot they clear stays open. A
// bot with no death in the window, or below both triggers, is barred from
// nothing, and a P.Atk of 0 prices as no damage, not as stats not in.
func TestDeathBars(t *testing.T) {
	type death struct {
		at  time.Duration
		npc int32
	}
	three := func(npc int32) []death {
		return []death{{2 * time.Hour, npc}, {2*time.Hour + 20*time.Minute, npc}, {2*time.Hour + 40*time.Minute, npc}}
	}
	one := []death{{2*time.Hour + 30*time.Minute, breakWolf4}}
	tests := []struct {
		name   string
		self   squire
		dp     int32
		deaths []death
		edit   func(b *Brain)
		spot   int // 0: the werewolves (breakWolf4), 1: the toads
		want   bool
	}{
		{name: "no death: as before", self: penal6, dp: 1, spot: 0},
		{name: "two deaths: not yet", self: penal6, dp: 1, deaths: three(breakWolf4)[:2], spot: 0},
		{name: "three deaths: the killers' spot", self: squire6, dp: 1, deaths: three(breakWolf4), spot: 0, want: true},
		{name: "three deaths: a spot its stats clear stays open", self: squire6, dp: 1, deaths: three(breakWolf4), spot: 1},
		{name: "three deaths: a spot its stats do not clear", self: penal6, dp: 1, deaths: three(0), spot: 1, want: true},
		{name: "three deaths: the toads killed it", self: squire6, dp: 1, deaths: three(toadNPC), spot: 1, want: true},
		{
			name: "one past the window", self: squire6, dp: 1, spot: 0,
			deaths: []death{{50 * time.Minute, breakWolf4}, {2 * time.Hour, breakWolf4}, {2*time.Hour + 30*time.Minute, breakWolf4}},
		},
		{name: "one death at penalty 3: the killers' spot", self: squire6, dp: 3, deaths: one, spot: 0, want: true},
		{name: "one death at penalty 3: a spot its stats clear", self: squire6, dp: 3, deaths: one, spot: 1},
		{name: "one death at penalty 2: not yet", self: penal6, dp: 2, deaths: one, spot: 1},
		{
			name: "window 0: off", self: squire6, dp: 1, deaths: three(breakWolf4), spot: 0,
			edit: func(b *Brain) { b.persona.Spots.DeathWindow = 0 },
		},
		{
			name: "stats not in: nothing clears", self: squire6, dp: 1, deaths: three(breakWolf4), spot: 1, want: true,
			edit: func(b *Brain) { b.world.Self.PAtkSpd = 0 },
		},
		{
			name: "P.Atk 0: no damage, nothing clears", self: squire6, dp: 1, deaths: three(breakWolf4), spot: 1, want: true,
			edit: func(b *Brain) { b.world.Self.PAtk = 0 },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newEarnBrain(t, tt.self, tt.dp, nil, breakWolves("wolves 4", 1000, 4, breakWolf4), earnSpot("toads", 3000))
			for _, d := range tt.deaths {
				b.spot.deaths = append(b.spot.deaths, deathMark{at: at(d.at), npc: d.npc})
			}
			if tt.edit != nil {
				tt.edit(b)
			}
			if got := b.deathBars(&b.cfg.Spots.spots[tt.spot], at(3*time.Hour)); got != tt.want {
				t.Fatalf("deathBars(spot %d) = %v, want %v", tt.spot, got, tt.want)
			}
		})
	}
}

// TestPackFitsPAtkZero checks a P.Atk of 0, a heavy death penalty's on a
// level 1 mystic (#773), prices the spot as one the bot's melee kills
// nothing at, so it does not fit by the model; stats not in yet still fall
// back to the level.
func TestPackFitsPAtkZero(t *testing.T) {
	b := newEarnBrain(t, squire6, 15, nil, earnSpot("toads", 3000))
	sp := &b.cfg.Spots.spots[0]
	if !b.packFits(sp, at(time.Second)) {
		t.Fatal("squire6 does not fit the toads")
	}
	b.world.Self.PAtk = 0
	if b.packFits(sp, at(time.Second)) {
		t.Fatal("P.Atk 0 fits the toads, want no damage priced")
	}
	b.world.Self.PAtkSpd = 0
	if !b.packFits(sp, at(time.Second)) {
		t.Fatal("stats not in: no fit, want the level alone")
	}
}

// TestDeathBreakerRun checks the breaker over a run of deaths (#773): a
// level 6 bot with a death penalty the werewolves kill claims, by the
// earning mode's step 2, the lowest werewolves and then the next each time
// it dies there, its penalty rising; after its third death in the window it
// claims none of the spots that killed it once their DeathAvoid has run
// out, where the bot without the breaker walks back to the first, and it
// claims again once the window has passed its deaths. The deaths go
// through the brain's event path: the killer is its target. The first
// death waits out the spotRetry the first claim's fruitless search set.
func TestDeathBreakerRun(t *testing.T) {
	type step struct {
		name string
		at   time.Duration
		// die is the template the bot dies to then revives, 0 for none;
		// penalty a raise after it, 0 for none.
		die     int32
		penalty int32
		// want and off are the spot held after the step's decision with the
		// breaker and without it, -1 for none.
		want, off int
	}
	steps := []step{
		{name: "the lowest werewolves", at: time.Second, want: 0, off: 0},
		{name: "died there: the next", at: 2 * time.Minute, die: breakWolf3, want: 1, off: 1},
		{name: "died there, penalty 2: the next", at: 10 * time.Minute, die: breakWolf4, penalty: 2, want: 2, off: 2},
		{name: "a third death: all avoided", at: 20 * time.Minute, die: breakWolf5, want: -1, off: -1},
		{name: "avoids run out: the killers' spots barred", at: 55 * time.Minute, want: -1, off: 0},
		{name: "the window passed: the lowest again", at: 2*time.Hour + 20*time.Minute + time.Second, want: 0, off: 0},
	}
	for _, breaker := range []bool{true, false} {
		b := newEarnBrain(t, penal6, 1, nil,
			breakWolves("wolves 3", 1000, 3, breakWolf3), breakWolves("wolves 4", 2000, 4, breakWolf4), breakWolves("wolves 5", 3000, 5, breakWolf5))
		// The breaker alone: its deaths land no kill, so the earning
		// mode's give-up (#772) would hold the bot stuck before the window
		// passed.
		b.persona.Spots.EarnGiveUp = 0
		if !breaker {
			b.persona.Spots.DeathWindow = 0
		}
		for _, s := range steps {
			now := at(s.at)
			if s.die != 0 {
				b.world.Apply(NPCInfo{ObjectID: breakKiller, NPCID: s.die, Attackable: true, Pos: b.world.Self.Position(now)}, now)
				b.world.Target = breakKiller
				if err := b.handle([]Event{Die{ObjectID: selfID}}, now); err != nil {
					t.Fatal(err)
				}
				if err := b.handle([]Event{Revive{ObjectID: selfID}, DeleteObject{ObjectID: breakKiller}}, now); err != nil {
					t.Fatal(err)
				}
				if s.penalty != 0 {
					b.world.Apply(SystemMessage{ID: msgDeathPenaltyLevelAdded, Number: s.penalty}, now)
				}
			}
			b.decide(now)
			got, want := -1, s.want
			if b.spot.held {
				got = b.spot.idx
			}
			if !breaker {
				want = s.off
			}
			if got != want {
				t.Fatalf("breaker %v, %s: spot %d, want %d", breaker, s.name, got, want)
			}
			if got >= 0 && !b.spot.earning {
				t.Fatalf("breaker %v, %s: spot %d not an earning one", breaker, s.name, got)
			}
		}
	}
}

// TestDeathShuns checks a bot the breaker holds picks no farm target of a
// template that killed it in the window (#773), but the other monsters of
// its spot; one with no death picks the nearest as before.
func TestDeathShuns(t *testing.T) {
	for _, tt := range []struct {
		name   string
		deaths int
		want   int32
	}{{"no death: the nearest", 0, breakKiller}, {"three toad deaths: the other", 3, breakOther}} {
		t.Run(tt.name, func(t *testing.T) {
			b := newEarnBrain(t, squire6, 1, nil, earnSpot("toads", 2000))
			b.decide(at(time.Second))
			if !b.spot.held {
				t.Fatal("no spot held")
			}
			b.spot.arrived = true
			b.world.Self.move = StopAt(b.spot.at)
			for i := range tt.deaths {
				b.spot.deaths = append(b.spot.deaths, deathMark{at: at(time.Duration(i) * time.Minute), npc: toadNPC})
			}
			c := b.spot.at
			b.world.Apply(NPCInfo{ObjectID: breakKiller, NPCID: toadNPC, Attackable: true, Pos: Point{X: c.X + 300, Y: c.Y, Z: c.Z}}, at(time.Second))
			b.world.Apply(NPCInfo{ObjectID: breakOther, NPCID: breakToad, Attackable: true, Pos: Point{X: c.X + 600, Y: c.Y, Z: c.Z}}, at(time.Second))
			if got := b.farmTarget(at(10 * time.Minute)); got != tt.want {
				t.Fatalf("farmTarget = %#x, want %#x", got, tt.want)
			}
		})
	}
}

// breakShipped models a level 1 Orc Mystic (class 49) of the home run of
// 2026-11-28 (#773) in hz30Worn with death penalty pen on b's Self, as its
// UserInfo would report it: the class's stats at its level in its gear with
// the Death Penalty's functions of that level (skill 5076).
func breakShipped(t *testing.T, b *Brain, dp *datapack.Datapack, pen int32) {
	t.Helper()
	var worn []datapack.Item
	for _, id := range hz30Worn {
		if it, ok := dp.Items[id]; ok {
			worn = append(worn, it)
		}
	}
	bd := charmodel.Build{Class: dp.Classes[49], Level: int(b.world.Self.Level), Mage: true, Worn: worn}
	if pen > 0 {
		bd.Funcs = dp.Skills[datapack.SkillRef{ID: 5076, Level: pen}].Funcs
		if len(bd.Funcs) == 0 {
			t.Fatalf("no Death Penalty level %d functions", pen)
		}
	}
	p := charmodel.Model(bd)
	s := &b.world.Self
	s.MaxHP, s.HP, s.MaxMP, s.MP = int32(p.MaxHP), int32(p.MaxHP), int32(p.MaxMP), int32(p.MaxMP)
	s.PAtk, s.MAtk, s.PAtkSpd, s.CastSpd = int32(p.PAtk), int32(p.MAtk), int32(p.PAtkSpd), int32(p.MAtkSpd)
	s.PDef, s.MDef, s.Accuracy, s.Evasion, s.Critical = int32(p.PDef), int32(p.MDef), int32(p.Accuracy), int32(p.Evasion), int32(p.Critical)
	s.RunSpeed = int32(p.RunSpeed)
}

// TestDeathBreakerShipped replays the death loop of #773 on the real
// datapack: a level 1 Orc Mystic with death penalty 1, which fits no spot by
// its model, takes the earning mode's pick at hz30At (step 1, else step 2's
// lowest monsters), a spot where by the model it dies before it kills, and
// dies there to its first monster, its penalty rising to 2 after the
// first death. Without the breaker each revive picks another such spot; with it,
// after the third death in the window, every spot it may still claim (of
// its level, under it, or to earn at) is one its penalized stats clear and
// that spawns nothing that killed it: on this datapack none, so it holds in
// town. The walk is the straight line, as no navigation is loaded.
func TestDeathBreakerShipped(t *testing.T) {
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
	for _, breaker := range []bool{true, false} {
		b := newSpotBrain(t, 1, spots...)
		b.cfg.Travel = travel
		b.persona.Role = RoleDamage
		if !breaker {
			b.persona.Spots.DeathWindow = 0
		}
		b.world.Self.ClassID = 49
		breakShipped(t, b, dp, 1)
		b.world.Apply(EtcStatusUpdate{DeathPenalty: 1}, t0)
		b.world.Apply(ItemList{Items: []Item{adenaStack(1000)}}, t0)
		b.world.Skills = map[int32]KnownSkill{}
		// pick is the spot the bot would claim at now: one that fits it, of
		// its level or under it, else the earning mode's first; -1 for none.
		pick := func(now time.Time) int {
			var cands []spotCand
			for i := range b.cfg.Spots.spots {
				sp := &b.cfg.Spots.spots[i]
				line := math.Sqrt(float64(horizontal2(hz30At, Point{X: sp.Center.X, Y: sp.Center.Y})))
				if line > float64(b.persona.Spots.Wander) || b.spot.avoid.held(i, now) {
					continue
				}
				if b.spotFits(sp, now) || b.lowerFits(sp, now) {
					t.Logf("breaker %v: fits %s (levels %d-%d)", breaker, sp.Maker, sp.MinLevel, sp.MaxLevel)
					return i
				}
				cands = append(cands, spotCand{i: i, d: line, line: line})
			}
			rich, low := b.earnOrder(cands, now)
			switch {
			case len(rich) > 0:
				return rich[0]
			case len(low) > 0:
				return low[0]
			}
			return -1
		}
		bd := b.build()
		penalties := []int32{1, 2, 2}
		for k, pen := range penalties {
			now := at(time.Duration(1+15*k) * time.Minute)
			i := pick(now)
			if i < 0 {
				t.Fatalf("breaker %v, death %d: no pick, want the death loop's", breaker, k+1)
			}
			sp := &b.cfg.Spots.spots[i]
			all := *sp
			all.Mobs = sp.Monsters
			kill, die, ok := b.packFight(&all, &bd, earnMargin, &crew{})
			t.Logf("breaker %v, death %d at penalty %d: %s (levels %d-%d): kill %.0f s, die %.0f s", breaker, k+1, b.world.Self.DeathPenalty, sp.Maker, sp.MinLevel, sp.MaxLevel, kill, die)
			if !ok || die >= kill {
				t.Fatalf("breaker %v, death %d: the model gives %s kill %.0f s, die %.0f s (ok %v): no death loop", breaker, k+1, sp.Maker, kill, die, ok)
			}
			r := b.cfg.Spots
			if _, ok := r.ClaimN([]int{i}, 1); !ok {
				t.Fatalf("breaker %v: %s full", breaker, sp.Maker)
			}
			b.spot.idx, b.spot.held, b.spot.earning, b.spot.at = i, true, true, Point{X: sp.Center.X, Y: sp.Center.Y, Z: sp.Z}
			b.world.Apply(NPCInfo{ObjectID: breakKiller, NPCID: sp.Monsters[0].NPCID, Attackable: true, Pos: b.spot.at}, now)
			b.world.Target = breakKiller
			if err := b.handle([]Event{Die{ObjectID: selfID}}, now); err != nil {
				t.Fatal(err)
			}
			if err := b.handle([]Event{Revive{ObjectID: selfID}, DeleteObject{ObjectID: breakKiller}}, now); err != nil {
				t.Fatal(err)
			}
			if next := min(k+1, len(penalties)-1); penalties[next] > pen {
				b.world.Apply(SystemMessage{ID: msgDeathPenaltyLevelAdded, Number: penalties[next]}, now)
				breakShipped(t, b, dp, penalties[next])
			}
		}
		now := at(31 * time.Minute)
		i := pick(now)
		if !breaker {
			if i < 0 {
				t.Fatal("no breaker: no pick after three deaths, want the loop going on")
			}
			sp := &b.cfg.Spots.spots[i]
			t.Logf("no breaker: back to %s (levels %d-%d)", sp.Maker, sp.MinLevel, sp.MaxLevel)
			continue
		}
		if i >= 0 {
			sp := &b.cfg.Spots.spots[i]
			all := *sp
			all.Mobs = sp.Monsters
			kill, die, ok := b.packFight(&all, &bd, earnMargin, &crew{})
			t.Fatalf("breaker: picks %s (levels %d-%d, kill %.0f s, die %.0f s, ok %v) at penalty %d, want it to hold in town", sp.Maker, sp.MinLevel, sp.MaxLevel, kill, die, ok, b.world.Self.DeathPenalty)
		}
		t.Logf("breaker: no spot clears its stats at penalty %d: it holds in town", b.world.Self.DeathPenalty)
	}
}
