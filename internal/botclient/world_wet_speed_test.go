package botclient

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestSelfWetSpeeds: a UserInfo the server sent with the bot in water
// carries the swim multiplier, so its land reading holds the swim speed as
// the run speed: the human mystics of #809 showed run speed 50 of 120. The
// world takes the wet reading there, the land one elsewhere.
func TestSelfWetSpeeds(t *testing.T) {
	land := Point{X: 0, Y: 0, Z: 0}
	pond := Point{X: 1000, Y: 0, Z: -100}
	// A human mystic running in water: bases 120, 78, 50 and multiplier
	// 50/120 read as on land give 50, 32, 20.
	wet := UserInfo{
		ObjectID: selfID, Name: "bot7", RunSpeed: 50, WalkSpeed: 32, SwimSpeed: 20, Running: true,
		Wet: botwire.Speeds{Run: 120, Walk: 78, Swim: 50},
	}
	for _, tt := range []struct {
		name            string
		pos             Point
		noWet           bool
		run, walk, swim int32
	}{
		{name: "in water", pos: pond, run: 120, walk: 78, swim: 50},
		{name: "on land", pos: land, run: 50, walk: 32, swim: 20},
		{name: "in water, no wet reading", pos: pond, noWet: true, run: 50, walk: 32, swim: 20},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newTestWorld(t)
			w.SetWater(nav.NewWater([]nav.WaterBox{{X1: 500, Y1: -100, X2: 1500, Y2: 100, MinZ: -200, MaxZ: -50}}))
			e := wet
			e.Pos = tt.pos
			if tt.noWet {
				e.Wet = botwire.Speeds{}
			}
			w.Apply(e, t0)
			s := &w.Self
			if s.RunSpeed != tt.run || s.WalkSpeed != tt.walk || s.SwimSpeed != tt.swim {
				t.Fatalf("speeds run %d walk %d swim %d, want %d %d %d", s.RunSpeed, s.WalkSpeed, s.SwimSpeed, tt.run, tt.walk, tt.swim)
			}
		})
	}
}
