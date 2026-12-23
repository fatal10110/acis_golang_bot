package botclient

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// idleBrain is a level 40 bot at the origin with 5,000 adena and the stats the
// model judges a fight by, on the split navigation (#1425): the spot "own" of
// its level in walking reach holds a pack that fails the model, and the gate-
// keeper's second destination, 1,000 adena, lies by spots past the wall under
// its level window: "best" 15 levels under it, "nearer" 7 and "deep" 30.
func idleBrain(t *testing.T) *Brain {
	t.Helper()
	own := testSpot("own", 700, 0, 38, 42, 9)
	mob := datapack.Mob{NPCID: 90001, Level: 40, Count: 6, Combat: datapack.Combat{
		HP: 150, PAtk: 4000, PDef: 20, MDef: 50, AtkSpd: 250, Crit: 4, STR: 40, CON: 43, DEX: 30, INT: 21, WIT: 20, MEN: 20,
	}}
	own.Mobs, own.Monsters = []datapack.Mob{mob}, []datapack.Mob{mob}
	own.Aggressive, own.AggroRange, own.Area = 6, 600, 4_000_000
	b := newSpotBrain(t, 40, own,
		testSpot("nearer", 8800, 0, 30, 33, 9), testSpot("best", 8600, 0, 22, 25, 9), testSpot("deep", 9200, 0, 8, 10, 9))
	setSquire(b, squire{level: 40, pAtk: 300, pDef: 200, evasion: 30, accuracy: 100, atkSpd: 300, maxHP: 1000}, 0)
	b.cfg.Travel = testTravelMap()
	b.persona.Newbie.MaxLevel = 0
	b.persona.Spots.Margin = 5
	b.world.Apply(ItemList{Items: []Item{adenaStack(5000)}}, t0)
	return b
}

// spotIndex is the index of the spot named name.
func spotIndex(t *testing.T, b *Brain, name string) int {
	t.Helper()
	for i := range b.cfg.Spots.spots {
		if b.cfg.Spots.spots[i].Maker == name {
			return i
		}
	}
	t.Fatalf("no spot %q", name)
	return -1
}

// TestLowerTrip checks the idle bot's trip (#1425): a bot whose spot of its
// level fails the model and that has none under its level window in walking
// reach takes the gatekeeper to one that fits, the spots 11 to 20 levels under
// it first, then those further under, then the nearer ones, each with room
// under its cap before one at its limit; within the travel policy's fare; never
// while it holds a spot that fits or has one in reach.
func TestLowerTrip(t *testing.T) {
	tests := []struct {
		name string
		edit func(b *Brain)
		// goal is the spot the trip goes to, "" for no trip.
		goal string
		held string
	}{
		{name: "the best tier first", goal: "best"},
		{name: "the best tier full: the deeper ones", goal: "deep", edit: func(b *Brain) { fillSpot(b, "best") }},
		{name: "the best tiers full: the nearer", goal: "nearer", edit: func(b *Brain) { fillSpot(b, "best"); fillSpot(b, "deep") }},
		{name: "every one full, none past its limit", edit: func(b *Brain) {
			b.persona.Spots.Overflow = false
			fillSpot(b, "best")
			fillSpot(b, "deep")
			fillSpot(b, "nearer")
		}},
		{name: "the fare short", edit: func(b *Brain) { b.world.Apply(ItemList{Items: []Item{adenaStack(999)}}, t0) }},
		{name: "the fare over the persona's cap", edit: func(b *Brain) { b.persona.Travel.MaxPrice = 999 }},
		{name: "within the gap of the last trip", edit: func(b *Brain) { b.trip.endedAt = at(time.Second - time.Minute) }},
		{name: "a lower spot in walking reach", held: "near", edit: withNear},
		{name: "the lower spot in reach full: a trip to one with room", goal: "best", edit: func(b *Brain) {
			b.persona.Spots.Overflow = false
			withNear(b)
			fillSpot(b, "near")
		}},
		{name: "the lower spot in reach full, Overflow on: shared past its cap", held: "near", edit: func(b *Brain) {
			withNear(b)
			fillSpot(b, "near")
		}},
		{name: "the lower spot in reach at its limit, Overflow on: a trip", goal: "best", edit: func(b *Brain) {
			withNear(b)
			r := b.cfg.Spots
			r.held[spotIndex(t, b, "near")] = r.limits[spotIndex(t, b, "near")]
		}},
		{name: "a gatekeeper trip off", edit: func(b *Brain) { b.persona.Travel.MaxPrice = 0 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := idleBrain(t)
			if tt.edit != nil {
				tt.edit(b)
			}
			b.ruleSpot(at(time.Second))
			got := ""
			if b.trip.v.active() {
				got = "?"
				for _, name := range []string{"best", "nearer", "deep"} {
					if sp := &b.cfg.Spots.spots[spotIndex(t, b, name)]; b.trip.goal.X >= sp.Center.X-100 && b.trip.goal.X <= sp.Center.X+100 {
						got = name
					}
				}
			}
			held := ""
			if b.spot.held {
				held = b.cfg.Spots.spots[b.spot.idx].Maker
			}
			if got != tt.goal || held != tt.held {
				t.Fatalf("trip to %q (goal %+v), held %q, want trip to %q, held %q", got, b.trip.goal, held, tt.goal, tt.held)
			}
		})
	}
}

// withNear adds "near", a spot under the bot's level window in walking reach.
func withNear(b *Brain) {
	b.cfg.Spots = NewSpotRegistry(append(b.cfg.Spots.Spots(), testSpot("near", 1000, 0, 3, 6, 9)), 1)
}

// fillSpot gives the spot named name no room under its cap: another bot holds it.
func fillSpot(b *Brain, name string) {
	r := b.cfg.Spots
	for i := range r.spots {
		if r.spots[i].Maker == name {
			for {
				if _, ok := r.ClaimN([]int{i}, 1); !ok {
					return
				}
			}
		}
	}
}

// TestLowerTripHoldsItsSpot checks a bot holding a spot that fits it takes no
// trip (#1425): the lower spot it holds is no candidate of its own pick (it
// leaves out the spot held), so the trip must not read that as a bot with none.
func TestLowerTripHoldsItsSpot(t *testing.T) {
	b := idleBrain(t)
	b.cfg.Spots = NewSpotRegistry(append(b.cfg.Spots.Spots(), testSpot("near", 1000, 0, 3, 6, 9)), 1)
	b.ruleSpot(at(time.Second))
	if !b.spot.held || b.trip.v.active() {
		t.Fatalf("held %v, trip %v: want the lower spot in reach claimed", b.spot.held, b.trip.v.active())
	}
	here := pickHere(t, b, at(time.Minute))
	if b.lowerTrip(here, at(time.Minute), 0) || b.trip.v.active() {
		t.Fatal("planned a trip while holding a lower spot that fits")
	}
}

// TestLogNoSpotTerms checks the terms logNoSpot adds to its INFO line (#1425):
// how many spots of the bot's level and under its window the model refuses, and
// the best of its level's kill, die and margin.
func TestLogNoSpotTerms(t *testing.T) {
	b := idleBrain(t)
	b.persona.Travel.MaxPrice = 0
	var logs bytes.Buffer
	b.cfg.log = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	b.ruleSpot(at(time.Second))
	line := logs.String()
	for _, want := range []string{
		"own_spots=1", "own_model=1", "own_covered=0", "own_bars=0", "lower_spots=3", "lower_model=0",
		"best_spot=own", "best_kill=", "best_die=", "best_margin=5",
	} {
		if !strings.Contains(line, want) {
			t.Errorf("log %q lacks %q", line, want)
		}
	}
	if !strings.Contains(line, noSpotNone) {
		t.Errorf("log %q lacks the reason %q", line, noSpotNone)
	}
	logs.Reset()
	b.spot.retryAt = time.Time{}
	b.ruleSpot(at(2 * time.Second))
	if strings.Contains(logs.String(), "own_spots") {
		t.Errorf("a repeated reason at DEBUG carries the terms: %q", logs.String())
	}
}

// TestHeadBackLowerTrip checks the member whose party ended (#933) among spots
// of its level that fail the model (#1425): where spotNear finds a spot of its
// level, it takes the lower trip at once, and says why when it plans none: the
// fare, or no spot on the map that fits it by the model.
func TestHeadBackLowerTrip(t *testing.T) {
	tests := []struct {
		name string
		edit func(b *Brain)
		trip bool
		log  string
	}{
		{name: "the fare carried", trip: true, log: "heading back"},
		{name: "the fare short", edit: func(b *Brain) { b.world.Apply(ItemList{Items: []Item{adenaStack(999)}}, t0) }, log: "no way back its adena pays"},
		{name: "no spot fits it by the model", edit: func(b *Brain) { b.cfg.Spots = NewSpotRegistry(b.cfg.Spots.Spots()[:1], 1) }, log: "none on the map fits it by the model"},
		{name: "a lower spot in reach: no trip, and not the fare named", edit: func(b *Brain) {
			withNear(b)
			b.world.Apply(ItemList{Items: []Item{adenaStack(999)}}, t0)
		}, log: "a lower spot that fits is in reach"},
		{name: "a spot of its level that fits near", edit: func(b *Brain) { b.persona.Spots.Margin = -1 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := idleBrain(t)
			var logs bytes.Buffer
			b.log = slog.New(slog.NewTextHandler(&logs, nil))
			if tt.edit != nil {
				tt.edit(b)
			}
			handleAt(t, b, t0, PartySmallWindowAll{LeaderID: pcID, Loot: 1, Members: []PartyMember{{ObjectID: pcID, Name: "other", Level: 50}}})
			ended := at(time.Second)
			handleAt(t, b, ended, PartySmallWindowDeleteAll{})
			b.headBackTick(ended.Add(partyEndSettle))
			if got := b.trip.v.active(); got != tt.trip {
				t.Fatalf("trip %v, want %v (log %q)", got, tt.trip, logs.String())
			}
			if tt.log == "" && logs.Len() != 0 || !strings.Contains(logs.String(), tt.log) {
				t.Fatalf("log %q, want %q", logs.String(), tt.log)
			}
		})
	}
}

// TestLowerTripGivesBackTheHeldSpot checks a bot that holds its own level's spot
// until the model refuses it (#1425): the trip it plans takes the spot back to
// the registry and no walk leads to it.
func TestLowerTripGivesBackTheHeldSpot(t *testing.T) {
	b := idleBrain(t)
	b.persona.Spots.Margin = -1
	b.ruleSpot(at(time.Second))
	own := spotIndex(t, b, "own")
	if !b.spot.held || b.spot.idx != own || b.cfg.Spots.held[own] != 1 {
		t.Fatalf("held %v at %d, want the own spot claimed", b.spot.held, b.spot.idx)
	}
	b.persona.Spots.Margin = 5
	b.ruleSpot(at(3 * time.Minute))
	if !b.trip.v.active() || b.spot.held || b.cfg.Spots.held[own] != 0 {
		t.Fatalf("trip %v, held %v, count on own %d: want a trip and the spot given back", b.trip.v.active(), b.spot.held, b.cfg.Spots.held[own])
	}
}

// TestClaimLowerTiered checks the order a bot that took a lower trip claims by
// (#1457): the trip's tiers first (11 to 20 levels under it, then further, then
// nearer), where a bot that took none claims the highest monsters; a tiered bot
// keeps its spot against one of a worse tier with higher monsters, and the
// overflow past a cap goes by tier too.
func TestClaimLowerTiered(t *testing.T) {
	const level = 20
	// "nearer" is 5 levels under the bot (tier 2), "best" 12 (tier 0).
	newBrain := func(tiered bool) *Brain {
		b := newSpotBrain(t, level, testSpot("nearer", 2000, 0, 12, 15, 9), testSpot("best", 3000, 0, 5, 8, 9))
		b.spot.tiered = tiered
		return b
	}
	claimed := func(b *Brain, now time.Time) string {
		t.Helper()
		if !b.claimLower(pickHere(t, b, now), now) || !b.spot.held {
			return ""
		}
		return b.cfg.Spots.spots[b.spot.idx].Maker
	}
	if got := claimed(newBrain(false), at(0)); got != "nearer" {
		t.Errorf("an untiered bot claimed %q, want the highest monsters, nearer", got)
	}
	b := newBrain(true)
	if got := claimed(b, at(0)); got != "best" {
		t.Fatalf("a tiered bot claimed %q, want the best tier", got)
	}
	if got := claimed(b, at(time.Hour)); got != "best" || b.cfg.Spots.held[spotIndex(t, b, "nearer")] != 0 {
		t.Errorf("a tiered bot holding the best tier re-picked %q, want it kept", got)
	}
}

// TestClaimOverLower checks the overflow of a tiered bot (#1457): past the caps
// it shares a spot of the first tier with one within its limit, not the least
// filled of any.
func TestClaimOverLower(t *testing.T) {
	b := newSpotBrain(t, 20, testSpot("nearer", 2000, 0, 12, 15, 9), testSpot("best", 3000, 0, 5, 8, 9))
	r := b.cfg.Spots
	best, nearer := spotIndex(t, b, "best"), spotIndex(t, b, "nearer")
	fillSpot(b, "best")
	if !r.WithinLimit(best, 1) || r.HasRoomFor(best, 1) {
		t.Fatalf("best at its cap %v, within its limit %v: want full under the cap, over within the limit", !r.HasRoomFor(best, 1), r.WithinLimit(best, 1))
	}
	order := []int{best, nearer}
	if i, ok := r.ClaimOverN(order, 1); !ok || i != nearer {
		t.Fatalf("ClaimOverN chose %d, want the emptier nearer", i)
	}
	r.ReleaseN(nearer, 1)
	if i, ok := r.ClaimOverLower(order, 20); !ok || i != best {
		t.Errorf("ClaimOverLower chose %d (%v), want the best tier's spot", i, ok)
	}
}
