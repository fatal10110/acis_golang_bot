package botclient

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestSwimBudget pins what a follower's swim may last (swimBudget, #1276): the
// breath scaled by swimBreathMargin plus the time the HP above the reserve
// outlasts the server's drowning, by the race, the mage or fighter rate, the
// HP left, the time already in water and the monsters in water.
func TestSwimBudget(t *testing.T) {
	const (
		human, elf, dwarf = botwire.RaceHuman, botwire.RaceElf, botwire.RaceDwarf
		fighter, mage     = int32(0), int32(10)
	)
	for _, tc := range []struct {
		name      string
		race      int32
		class     int32
		hp, maxHP int32
		wet       time.Duration
		mobs      int
		want      float64 // seconds
	}{
		// 0.5 x 60 + 0.5 / 0.001724.
		{"human fighter, full HP", human, fighter, 1000, 1000, 0, 0, 320.3},
		// 0.5 x 90 + 0.5 / (1.5 x 0.001724).
		{"elf fighter", elf, fighter, 1000, 1000, 0, 0, 238.3},
		{"elf mage", elf, mage, 1000, 1000, 0, 0, 45 + 0.5/(1.5*0.002698)},
		{"dwarf fighter", dwarf, fighter, 1000, 1000, 0, 0, 24 + 0.5/(0.8*0.001724)},
		{"human mage", human, mage, 1000, 1000, 0, 0, 30 + 0.5/0.002698},
		// The HP reserve is half of max HP, so a bot at it has the breath only.
		{"half HP", human, fighter, 500, 1000, 0, 0, 30},
		{"three quarters HP", human, fighter, 750, 1000, 0, 0, 30 + 0.25/0.001724},
		{"20 s in water", human, fighter, 1000, 1000, 20 * time.Second, 0, 20 + 0.5/0.001724},
		{"breath spent", human, fighter, 1000, 1000, 2 * time.Minute, 0, 0.5 / 0.001724},
		{"two monsters in water", human, fighter, 1000, 1000, 0, 2, 30 + 0.3/0.001724},
		{"monsters take the reserve", human, fighter, 1000, 1000, 0, 5, 30},
		{"max HP unknown", human, fighter, 0, 0, 0, 0, 24},
		{"dead", human, fighter, 0, 1000, 0, 0, 24},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &SelfState{Race: tc.race, ClassID: tc.class, HP: tc.hp, MaxHP: tc.maxHP}
			got := swimBudget(s, tc.wet, tc.mobs).Seconds()
			if got < tc.want-0.5 || got > tc.want+0.5 {
				t.Errorf("swimBudget = %.1f s, want %.1f", got, tc.want)
			}
		})
	}
}

// TestFollowerSwimBudget checks a follower's swim against the river of
// #942 with a swim speed whose one breath (24 s, 360 units) does not cover
// its 608 units: a follower with the HP to drown on swims across, and one
// without, or with monsters in the water, or a dead one, keeps the dry way;
// any other walk keeps the one-breath limit.
func TestFollowerSwimBudget(t *testing.T) {
	n := testRiverNav(t)
	for _, tc := range []struct {
		name      string
		hp, maxHP int32
		purpose   walkPurpose
		mobs      int
		swims     bool
	}{
		{"full HP", 1000, 1000, walkFollow, 0, true},
		{"HP unknown", 0, 0, walkFollow, 0, false},
		{"half HP", 500, 1000, walkFollow, 0, false},
		{"hurt but past the reserve", 800, 1000, walkFollow, 0, true},
		{"monsters in the water", 1000, 1000, walkFollow, 5, false},
		{"a monster in the water", 1000, 1000, walkFollow, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _, _ := newNavBrain(t, n, Persona{}, riverPoint(150, 100))
			b.world.Self.SwimSpeed = 15
			b.world.Self.HP, b.world.Self.MaxHP = tc.hp, tc.maxHP
			for i := range tc.mobs {
				b.world.Objects[int32(5000+i)] = &Object{Kind: KindNPC, Attackable: true, move: StopAt(riverPoint(218, 100+10*i))}
			}
			if tc.mobs > 0 {
				// Not a ground-level monster of the dry side.
				b.world.Objects[9000] = &Object{Kind: KindNPC, Attackable: true, move: StopAt(riverPoint(150, 100))}
			}
			a, st := b.goTo(riverPoint(290, 100), 0, tc.purpose, t0)
			if st != walkWalking || a.kind != ActMove {
				t.Fatalf("status %v kind %v (%s), want a move", st, a.kind, b.walk.reason)
			}
			if got := swimsRoute(b); got != tc.swims {
				t.Errorf("route swims %v, want %v (swim limit %.0f units)", got, tc.swims, b.walk.plan.Swim)
			}
		})
	}
	t.Run("not a follower", func(t *testing.T) {
		b, _, _ := newNavBrain(t, n, Persona{}, riverPoint(150, 100))
		b.world.Self.SwimSpeed = 15
		b.goTo(riverPoint(290, 100), 0, walkPlace, t0)
		if got, want := b.walk.plan.Swim, 15*swimBreath.Seconds(); got != want {
			t.Errorf("plan.Swim of a place walk = %.0f, want one breath %.0f", got, want)
		}
	})
}

// swimsRoute reports whether the brain's planned route swims.
func swimsRoute(b *Brain) bool {
	route := make([]location.Location, len(b.walk.planned))
	for i, p := range b.walk.planned {
		route[i] = toLoc(p)
	}
	return b.walk.plan.LongestSwim(route) > 0
}

// TestTrackWet checks the time in water a stop of the walk sees: from the
// last stop in the dry when it finds the bot wet, reset when it stands dry.
func TestTrackWet(t *testing.T) {
	n := testRiverNav(t)
	b, _, _ := newNavBrain(t, n, Persona{}, riverPoint(150, 100))
	at := func(p Point, d time.Duration) time.Duration {
		b.world.Self.move = StopAt(p)
		b.trackWet(t0.Add(d))
		return b.walk.wetFor(t0.Add(d))
	}
	if got := at(riverPoint(150, 100), 0); got != 0 {
		t.Fatalf("dry: %v", got)
	}
	if got := at(riverPoint(218, 100), 40*time.Second); got != 40*time.Second {
		t.Errorf("first stop in water 40 s after the last dry one: %v, want 40 s", got)
	}
	if got := at(riverPoint(225, 100), 70*time.Second); got != 70*time.Second {
		t.Errorf("30 s on: %v, want 70 s", got)
	}
	if got := at(riverPoint(290, 100), 90*time.Second); got != 0 {
		t.Errorf("ashore: %v, want 0", got)
	}
}

// TestFollowWaterGiveUp checks the follow that stays unreachable because of
// water (#1276): one INFO line and one count per episode, whatever the
// number of plans, a new episode after a follow plan finds a route, and
// none for a follow that is unreachable on dry ground.
func TestFollowWaterGiveUp(t *testing.T) {
	n := testRiverNav(t)
	b, _, reg := newNavBrain(t, n, Persona{}, riverPoint(150, 100))
	var logs bytes.Buffer
	b.log = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	b.world.Self.SwimSpeed = 0
	lines := func() int { return strings.Count(logs.String(), `msg="follow unreachable by water"`) }
	count := func() uint64 { return reg.Collect(t0).NavFollowWater }

	// The leader stands in the river and the bot cannot swim.
	for i, dest := range []Point{riverPoint(218, 100), riverPoint(220, 120), riverPoint(222, 100)} {
		if _, st := b.goTo(dest, 0, walkFollow, t0); st != walkUnreachable {
			t.Fatalf("plan %d: status %v, want unreachable", i, st)
		}
		if lines() != 1 || count() != 1 {
			t.Fatalf("plan %d: %d lines, count %d, want one of each\n%s", i, lines(), count(), logs.String())
		}
	}
	for _, want := range []string{"level=INFO", "leader_wet=true", "swim_speed=0", "reason="} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("line %q lacks %q", logs.String(), want)
		}
	}
	// A route to a dry leader ends the episode; the next give-up is a new one.
	if _, st := b.goTo(riverPoint(100, 100), 0, walkFollow, t0); st != walkWalking {
		t.Fatalf("dry leader: status %v", st)
	}
	if _, st := b.goTo(riverPoint(218, 100), 0, walkFollow, t0); st != walkUnreachable {
		t.Fatalf("second episode: status %v, want unreachable", st)
	}
	if lines() != 2 || count() != 2 {
		t.Errorf("after a route: %d lines, count %d, want 2 each", lines(), count())
	}
}

// TestFollowerSwimRegrows checks that a follower whose swim search kept the dry
// route because its HP left no budget searches again, with no move of its
// own or its leader's, once its HP has grown the swim limit past what the
// search ran with (walker.keptDry).
func TestFollowerSwimRegrows(t *testing.T) {
	n := testRiverNav(t)
	b, _, _ := newNavBrain(t, n, Persona{}, riverPoint(150, 100))
	b.world.Self.SwimSpeed = 15
	b.world.Self.HP, b.world.Self.MaxHP = 500, 1000
	dest := riverPoint(290, 100)
	if _, st := b.goTo(dest, 0, walkFollow, t0); st != walkWalking || swimsRoute(b) || !b.walk.keptDry.ok {
		t.Fatalf("hurt: status %v, swims %v, keptDry %+v, want the dry route kept", st, swimsRoute(b), b.walk.keptDry)
	}
	b.world.Self.HP = 1000
	dest.Y += 300
	if _, st := b.goTo(dest, 0, walkFollow, t0); st != walkWalking || !swimsRoute(b) {
		t.Errorf("healed: status %v, swims %v, want a swim", st, swimsRoute(b))
	}
}

// TestHurtFollowerSwimsAshore checks that a follower in water whose breath is
// spent and whose HP is under the reserve, so its swim budget is nothing,
// keeps one breath's limit (never less) and swims to land, its segments
// passing the walker's checks, instead of giving up or asking /unstuck:
// staying in water is what drowns it.
func TestHurtFollowerSwimsAshore(t *testing.T) {
	n := testRiverNav(t)
	b, _, _ := newNavBrain(t, n, Persona{}, riverPoint(218, 100))
	b.world.Self.SwimSpeed = 50
	b.world.Self.HP, b.world.Self.MaxHP = 40, 100
	b.walk.wet.since, b.walk.wet.dry = t0.Add(-5*time.Minute), t0.Add(-5*time.Minute)
	a, st := b.goTo(riverPoint(290, 100), 0, walkFollow, t0)
	if got, want := b.walk.plan.Swim, b.walk.breath; got != want || want <= 0 {
		t.Errorf("follow swim limit %.0f, want the one breath %.0f", got, want)
	}
	if st != walkWalking || a.kind != ActMove || b.walk.escaping {
		t.Errorf("status %v kind %v escaping %v (%s), want a move toward land", st, a.kind, b.walk.escaping, b.walk.reason)
	}
	if !b.walk.segmentOK(moveOrigin(a.payload), moveTarget(a.payload)) {
		t.Error("the first segment fails the walker's checks")
	}
}

// TestFollowerSwimsToLeaderInWater checks the budget on a destination in
// water (#1276), the swimRoute path: a leader in the river, about 288 units
// from either bank, is past the 240 units of one breath of a swim speed of
// 10. A follower with the HP to drown on swims to it; a dwarf at half HP,
// whose budget is its one breath, ends unreachable, with one INFO line and
// one count of the follow that stays unreachable because of water.
func TestFollowerSwimsToLeaderInWater(t *testing.T) {
	n := testRiverNav(t)
	leader := riverPoint(218, 100)
	for _, tc := range []struct {
		name      string
		hp, maxHP int32
		race      int32
		swims     bool
	}{
		{"full HP", 1000, 1000, botwire.RaceDwarf, true},
		{"dwarf at half HP", 500, 1000, botwire.RaceDwarf, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _, reg := newNavBrain(t, n, Persona{}, riverPoint(150, 100))
			var logs bytes.Buffer
			b.log = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
			b.world.Self.SwimSpeed = 10
			b.world.Self.Race = tc.race
			b.world.Self.HP, b.world.Self.MaxHP = tc.hp, tc.maxHP
			a, st := b.goTo(leader, 0, walkFollow, t0)
			lines := strings.Count(logs.String(), `msg="follow unreachable by water"`)
			count := reg.Collect(t0).NavFollowWater
			if tc.swims {
				if st != walkWalking || a.kind != ActMove || !swimsRoute(b) {
					t.Fatalf("status %v kind %v swims %v (%s), want a swim to the leader", st, a.kind, swimsRoute(b), b.walk.reason)
				}
				if lines != 0 || count != 0 {
					t.Errorf("%d lines, count %d for a follow that swims, want none", lines, count)
				}
				return
			}
			if st != walkUnreachable {
				t.Fatalf("status %v (%s), want unreachable", st, b.walk.reason)
			}
			if lines != 1 || count != 1 {
				t.Errorf("%d lines, count %d, want one of each\n%s", lines, count, logs.String())
			}
			for _, want := range []string{"level=INFO", "leader_wet=true", "swim_speed=10"} {
				if !strings.Contains(logs.String(), want) {
					t.Errorf("line %q lacks %q", logs.String(), want)
				}
			}
		})
	}
}
