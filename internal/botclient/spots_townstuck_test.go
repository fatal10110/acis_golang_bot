package botclient

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// farPolicy shrinks the reach of b's persona to the split navigation:
// spots within 2000 claimed, 3000 wandered to, farWalk walked to (#905).
func farPolicy(b *Brain, farWalk int32) {
	p := &b.persona.Spots
	p.MaxTravel, p.Wander, p.FarWalk = 2000, 3000, farWalk
}

// TestClaimFar checks claimFar (#905) on the split navigation: a solo bot
// at the origin with no spot of its level within Wander and no trip walks
// to the nearest one in its SCC within FarWalk, else to one under its level
// window as a fallback, and to none past FarWalk, across the wall, or with
// FarWalk off: then its pick says why (spotWhy).
func TestClaimFar(t *testing.T) {
	tests := []struct {
		name    string
		level   int32
		farWalk int32
		spots   []datapack.Spot
		// taken are the spots other bots hold, one each.
		taken []int
		want  string
		lower bool
	}{
		{
			name: "far spot of its level", level: 5, farWalk: 12000,
			spots: []datapack.Spot{testSpot("high", 1000, 0, 30, 32, 9), testSpot("far", 8000, 8000, 4, 6, 9)}, want: "far",
		},
		{
			name: "nearest walk first", level: 5, farWalk: 12000,
			spots: []datapack.Spot{testSpot("far", 8000, 8000, 4, 6, 9), testSpot("north", 0, 5000, 4, 6, 9)}, want: "north",
		},
		{
			name: "full one passed over", level: 5, farWalk: 12000,
			spots: []datapack.Spot{testSpot("north", 0, 5000, 4, 6, 1), testSpot("far", 8000, 8000, 4, 6, 9)}, taken: []int{0}, want: "far",
		},
		{
			name: "its level before a lower one", level: 10, farWalk: 12000,
			spots: []datapack.Spot{testSpot("low", 0, 5000, 1, 3, 9), testSpot("far", 8000, 8000, 9, 11, 9)}, want: "far",
		},
		{
			name: "a lower one as a fallback", level: 10, farWalk: 12000,
			spots: []datapack.Spot{testSpot("low", 0, 5000, 1, 3, 9)}, want: "low", lower: true,
		},
		{
			name: "past FarWalk", level: 5, farWalk: 10000,
			spots: []datapack.Spot{testSpot("far", 8000, 8000, 4, 6, 9)},
		},
		{
			name: "across the wall", level: 5, farWalk: 20000,
			spots: []datapack.Spot{testSpot("east", 16000, 8000, 4, 6, 9)},
		},
		{
			name: "FarWalk off", level: 5, farWalk: 0,
			spots: []datapack.Spot{testSpot("far", 8000, 8000, 4, 6, 9)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newSpotBrain(t, tt.level, tt.spots...)
			farPolicy(b, tt.farWalk)
			for _, i := range tt.taken {
				if _, ok := b.cfg.Spots.claimN([]int{i}, 1); !ok {
					t.Fatalf("spot %d: no room", i)
				}
			}
			b.ruleSpot(at(time.Second))
			v := &b.spot
			got := ""
			if v.held {
				got = tt.spots[v.idx].Maker
			}
			if got != tt.want || v.lower != tt.lower {
				t.Fatalf("spot %q lower %v, want %q lower %v", got, v.lower, tt.want, tt.lower)
			}
			wantWhy := ""
			if tt.want == "" {
				wantWhy = noSpotNone
			}
			if why := b.spotWhy(); why != wantWhy {
				t.Fatalf("spotWhy = %q, want %q", why, wantWhy)
			}
		})
	}
}

// TestNoSpotLog checks logNoSpot's rate (#905): a bot whose pick finds no
// spot logs why at INFO, repeats it at DEBUG on the picks of the next
// noSpotLogEvery, then at INFO again, and logs a changed reason at INFO at
// once; a pick that claims a spot clears the reason.
func TestNoSpotLog(t *testing.T) {
	b := newSpotBrain(t, 5, testSpot("far", 8000, 8000, 4, 6, 9))
	farPolicy(b, 10000)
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
	b.cfg.Spots = NewSpotRegistry([]datapack.Spot{testSpot("north", 0, 5000, 4, 6, 9)}, 1)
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
