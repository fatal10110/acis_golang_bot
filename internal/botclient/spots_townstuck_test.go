package botclient

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// nearPolicy shrinks the reach of b's persona to the split navigation:
// spots within 2000 claimed, 3000 wandered to, no far walk (claimFar).
func nearPolicy(b *Brain) {
	p := &b.persona.Spots
	p.MaxTravel, p.Wander, p.FarWalk = 2000, 3000, 0
}

// TestNoSpotLog checks logNoSpot's rate (#905): a bot whose pick finds no
// spot logs why at INFO, repeats it at DEBUG on the picks of the next
// noSpotLogEvery, then at INFO again, and logs a changed reason at INFO at
// once; a pick that claims a spot clears the reason.
func TestNoSpotLog(t *testing.T) {
	b := newSpotBrain(t, 5, testSpot("far", 8000, 8000, 4, 6, 9))
	nearPolicy(b)
	var logs bytes.Buffer
	b.cfg.log = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	steps := []struct {
		at    time.Duration
		full  bool
		level string
		why   string
	}{
		{at: time.Second, level: "INFO", why: noSpotNone},
		{at: time.Second + spotRetry, level: "DEBUG", why: noSpotNone},
		{at: time.Second + 9*spotRetry, level: "DEBUG", why: noSpotNone},
		{at: time.Second + 10*spotRetry, level: "INFO", why: noSpotNone},
		{at: time.Second + 11*spotRetry, level: "DEBUG", why: noSpotNone},
		{at: time.Second + 12*spotRetry, full: true, level: "INFO", why: noSpotFull},
	}
	for _, st := range steps {
		logs.Reset()
		if st.full {
			// A spot of its level in reach, full and with no room past its
			// cap or beside it.
			b.cfg.Spots = NewSpotRegistry([]datapack.Spot{testSpot("near", 500, 0, 4, 6, 1)}, 1)
			if _, ok := b.cfg.Spots.claimN([]int{0}, 1); !ok {
				t.Fatal("near: no room")
			}
			b.persona.Spots.Overflow, b.persona.Spots.Beside = false, false
		}
		b.ruleSpot(at(st.at))
		if want := "level=" + st.level + ` msg="` + st.why + `"`; !strings.Contains(logs.String(), want) {
			t.Fatalf("at %v: logged %q, want %s", st.at, logs.String(), want)
		}
		if why := b.spotWhy(); why != st.why {
			t.Fatalf("at %v: spotWhy = %q, want %q", st.at, why, st.why)
		}
	}
	b.cfg.Spots = NewSpotRegistry([]datapack.Spot{testSpot("north", 0, 2500, 4, 6, 9)}, 1)
	b.ruleSpot(at(time.Second + 13*spotRetry))
	if !b.spot.held || b.spot.why != "" || b.spotWhy() != "" {
		t.Fatalf("after a claim: held %v, why %q, spotWhy %q, want held and no reason", b.spot.held, b.spot.why, b.spotWhy())
	}
}

// TestSpotWhy checks the gates spotWhy reports ahead of the latest pick's
// reason (#905): a party member following its leader is checked in its
// own tests; here a town spell, the town preparation, the earning mode's
// give-up (Status.Stuck's), a trip and a spot farmed.
func TestSpotWhy(t *testing.T) {
	tests := []struct {
		name  string
		setup func(b *Brain)
		want  string
	}{
		{name: "latest pick", want: noSpotNone},
		{name: "town spell", setup: func(b *Brain) {
			b.persona.Town = TownPersona().Town
			b.rota.until = at(time.Hour)
		}, want: noSpotTown},
		{name: "farming spell", setup: func(b *Brain) {
			b.persona.Town = TownPersona().Town
			b.rota.farm, b.rota.until = true, at(time.Hour)
		}, want: noSpotNone},
		{name: "preparing", setup: func(b *Brain) { b.prep.armed = true }, want: noSpotPrep},
		{name: "earning gave up", setup: func(b *Brain) { b.spot.earn.stuck = true }},
		{name: "on a trip", setup: func(b *Brain) { b.trip.v = npcVisit{npcID: 30256} }},
		{name: "farming", setup: func(b *Brain) { b.spot.held = true }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newSpotBrain(t, 5)
			b.spot.why = noSpotNone
			if tt.setup != nil {
				tt.setup(b)
			}
			if got := b.spotWhy(); got != tt.want {
				t.Fatalf("spotWhy = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestHopFarms checks the town hop's guard (#905): a rotating town bot of
// level 5 hops only to a town within Wander of a spot of its level, so it
// is not left where its farming spells find none; a town bot that does not
// rotate (no spot registry) hops anywhere it can pay.
func TestHopFarms(t *testing.T) {
	now := at(time.Hour)
	tests := []struct {
		name    string
		spots   []datapack.Spot
		rotates bool
		wantHop bool
	}{
		{
			name: "spot of its level by the town", rotates: true, wantHop: true,
			spots: []datapack.Spot{testSpot("by the hop", 95000+30000, 0, 4, 6, 9)},
		},
		{
			name: "spot of its level past Wander", rotates: true,
			spots: []datapack.Spot{testSpot("past wander", 95000+50000, 0, 4, 6, 9)},
		},
		{
			name: "spot by the town above its level", rotates: true,
			spots: []datapack.Spot{testSpot("high", 95000, 0, 20, 22, 9)},
		},
		{name: "no rotation", wantHop: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// 5000 adena pays the hop to the town at X 95000 only
			// (townTravelMap).
			b := newTownBrain(t, 5000)
			b.world.Self.Level = 5
			if tc.rotates {
				b.cfg.Spots = NewSpotRegistry(tc.spots, 1)
				b.rota = townRota{until: now.Add(time.Minute)}
			}
			b.trip.hopAt = now
			if got := b.planHop(now); got != tc.wantHop {
				t.Fatalf("planHop = %v, want %v", got, tc.wantHop)
			}
			if tc.wantHop && b.trip.dest.at.X != 95000 {
				t.Fatalf("hop to %+v, want the town at X 95000", b.trip.dest.at)
			}
		})
	}
}

// TestNoSpotReason checks the reason a solo bot's empty pick records and
// logs at INFO (#905): no place on the navigation, a spot of its level only
// past walking reach, and no spot of the map that fits it by the model.
func TestNoSpotReason(t *testing.T) {
	tests := []struct {
		name  string
		brain func(t *testing.T) *Brain
		want  string
	}{
		{name: "off the navigation", brain: func(t *testing.T) *Brain {
			p := DefaultPersona()
			p.IdleChance = 0
			b, _ := newTestBrain(t, p)
			b.world.Self.Level = 5
			b.cfg.Spots = NewSpotRegistry([]datapack.Spot{testSpot("near", 500, 0, 4, 6, 9)}, 1)
			return b
		}, want: noSpotUnplaced},
		{name: "past reach", brain: func(t *testing.T) *Brain {
			b := newSpotBrain(t, 5, testSpot("far", 8000, 8000, 4, 6, 9))
			nearPolicy(b)
			return b
		}, want: noSpotNone},
		{name: "none fits", brain: func(t *testing.T) *Brain {
			b := newSpotBrain(t, 5, testSpot("high", 8000, 8000, 20, 25, 9))
			nearPolicy(b)
			return b
		}, want: noSpotUnfit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := tt.brain(t)
			var logs bytes.Buffer
			b.cfg.log = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
			b.ruleSpot(at(time.Second))
			if want := `level=INFO msg="` + tt.want + `"`; !strings.Contains(logs.String(), want) {
				t.Fatalf("logged %q, want %s", logs.String(), want)
			}
			if !strings.Contains(logs.String(), " char_level=5 ") {
				t.Fatalf("logged %q, want char_level=5", logs.String())
			}
			if why := b.spotWhy(); why != tt.want {
				t.Fatalf("spotWhy = %q, want %q", why, tt.want)
			}
		})
	}
}
