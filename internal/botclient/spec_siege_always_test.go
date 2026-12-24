package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Features: siege.
//
// The walk out of a running battlefield is always on: a persona whose set does
// not name the siege still walks out of the battlefield a notice 283 showed
// running, and its own teleport ends that walk (the bot is no longer inside, so
// no further move of the rule is written).
func TestSpecSiegeLeaveIsAlwaysOn(t *testing.T) {
	cfg := siegeSpecConfig(t, false)
	cfg.Persona.Features &^= botclient.FeatureSet(1) << botclient.FeatureSiege
	s := newSpec(t, cfg)
	siegeSpecEnters(s, 3300, 0)
	s.feed(siegeSpecEntered)
	moves := siegeSpecMoves(s.played(30*time.Second), "siege leave")
	if len(moves) == 0 || moves[0].To.X >= 3000 {
		t.Fatalf("moves %#v, want a walk out of the battlefield", moves)
	}

	s = newSpec(t, cfg)
	siegeSpecEnters(s, 3300, 0)
	s.feed(siegeSpecEntered)
	if len(siegeSpecMoves(s.played(2500*time.Millisecond), "siege leave")) == 0 {
		t.Fatal("no walk out of the battlefield to interrupt")
	}
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 0}})
	if later := siegeSpecMoves(s.played(30*time.Second), "siege leave"); len(later) != 0 {
		t.Fatalf("%d moves of rule siege leave after the bot's own teleport out, want none", len(later))
	}
}
