package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The specs of the hunter's spots and of the farming at one.

// spotAt is a farming spot named name around x, for levels min to max.
func spotAt(name string, x int32, minLevel, maxLevel int) datapack.Spot {
	return datapack.Spot{Maker: name, Center: datapack.Point{X: x}, MinLevel: minLevel, MaxLevel: maxLevel, MaximumNPCs: 3}
}

// onSpots is the hunter's configuration on the ground of spots, one bot a
// spot.
func onSpots(t *testing.T, spots ...datapack.Spot) botclient.BrainConfig {
	cfg := hunterConfig(t)
	cfg.Spots = botclient.NewSpotRegistry(spots, 1)
	return cfg
}

// walksToSpot fails the spec unless the next frame is rule spot's walk that ends
// near x.
func (s *spec) walksToSpot(x int32) {
	s.t.Helper()
	rule, p := s.next(20 * time.Second)
	move, ok := p.(botwire.ClientMoveBackwardToLocation)
	if rule != "spot" || !ok || move.To.X < x-200 || move.To.X > x+200 {
		s.t.Fatalf("next frame = rule %q %#v, want a walk of rule spot to x %d", rule, p, x)
	}
}

// Features: spots.
//
// The hunter claims a spot that fits its level, the near one of two that do,
// and walks to it.
func TestSpecHunterSpotClaims(t *testing.T) {
	for _, tt := range []struct {
		name  string
		spots []datapack.Spot
		want  int32
	}{
		{name: "the near of two", spots: []datapack.Spot{spotAt("far", 1500, 18, 22), spotAt("near", 700, 18, 22)}, want: 700},
		{name: "the one that fits", spots: []datapack.Spot{spotAt("low", 700, 3, 6), spotAt("fits", 1500, 18, 22)}, want: 1500},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newHunter(t, onSpots(t, tt.spots...))
			s.walksToSpot(tt.want)
		})
	}
}

// Features: spots.
//
// Two hunters of one process keep off each other's spot.
func TestSpecHunterSpotsAreNotShared(t *testing.T) {
	cfg := onSpots(t, spotAt("near", 700, 18, 22), spotAt("far", 1500, 18, 22))
	first := newHunter(t, cfg)
	first.walksToSpot(700)
	other := newHunter(t, cfg)
	other.walksToSpot(1500)
}

// Features: spots, combat.
//
// The hunter takes no spot while it fights.
func TestSpecHunterSpotWaitsForTheFight(t *testing.T) {
	s := newHunter(t, onSpots(t, spotAt("near", 700, 18, 22)))
	s.feed(botclient.AutoAttackStart{ObjectID: selfID})
	s.quiet(20 * time.Second)
	s.feed(botclient.AutoAttackStop{ObjectID: selfID})
	s.walksToSpot(700)
}

// hunterAtSpot is a hunter at its spot around x 700, having walked there.
func hunterAtSpot(t *testing.T) *spec {
	t.Helper()
	s := newHunter(t, onSpots(t, spotAt("near", 700, 18, 22)))
	s.walksToSpot(700)
	at := botclient.Point{X: 700}
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: at})
	s.played(10 * time.Second)
	return s
}

// Features: spots.
//
// A hunter taken far from its spot walks back.
func TestSpecHunterSpotWalksBack(t *testing.T) {
	for _, tt := range []struct {
		name  string
		x     int32
		walks bool
	}{
		{name: "beyond the leash", x: 4000, walks: true},
		{name: "inside the leash", x: 1700},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := hunterAtSpot(t)
			s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: tt.x}})
			if !tt.walks {
				s.quiet(20 * time.Second)
				return
			}
			rule, p := s.next(20 * time.Second)
			move, ok := p.(botwire.ClientMoveBackwardToLocation)
			if rule != "spot" || !ok || move.To.X >= tt.x {
				t.Fatalf("next frame = rule %q %#v, want a walk back", rule, p)
			}
		})
	}
}

// Features: farming, spots.
//
// At its spot the hunter picks a fight with a monster it sees: the nearer of
// two.
func TestSpecHunterFarmsAtItsSpot(t *testing.T) {
	s := hunterAtSpot(t)
	s.feed(wolf(backWolfID, 1100), wolf(wolfID, 800))
	s.want(20*time.Second, "farm", botwire.ClientAction{ObjectID: wolfID, Origin: botwire.Point{X: 700}})
}
