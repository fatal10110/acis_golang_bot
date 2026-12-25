package botclient_test

// The fleet's memory of deadly spots (#1564): what a death and a stay of a bot
// write into the process's spot registry, which both brains do, and the bar the
// record earns a spot, which only the new brain reads (its white-box tests are
// internal/brain/spots/fleet_test.go).

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

func init() {
	registerSpecs(TestSpecFleetRecordsDeathsAndStays)
}

// fleetBot is a bot of level 20 farming the one spot of reg where it enters the
// world, with the stay's bookkeeping on (an outcome queue), played until it
// holds the spot.
func fleetBot(t *testing.T, reg *botclient.SpotRegistry) *spec {
	t.Helper()
	cfg := specConfig()
	cfg.Outcomes = botclient.NewOutcomeQueue()
	cfg.Spots, cfg.Nav = reg, botclient.FixtureNav(t)
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0))
	s.framesFor(10 * time.Second)
	if reg.Held(0) != 1 {
		t.Fatal("the bot holds no spot")
	}
	return s
}

// Features: outcome, death, spots.
//
// A death to a monster at the spot the bot holds is in the fleet's record of
// the spot, and so is the stay it ends; a death to a player (a GM's kill is
// one) or to nothing that attacked the bot is not a spot's, though the stay is.
func TestSpecFleetRecordsDeathsAndStays(t *testing.T) {
	const foe int32 = 0x10000fff
	for _, tt := range []struct {
		name   string
		attack func(s *spec)
		deaths int
	}{
		{"a monster's", func(s *spec) {
			s.feed(monster(firstWolf, 20001, botclient.Point{X: 30}))
			s.feed(hitBy(firstWolf)...)
		}, 1},
		{"a player's", func(s *spec) {
			s.feed(botclient.CharInfo{ObjectID: foe, Name: "Foe", PvPFlag: 1, Pos: botclient.Point{X: 30}})
			s.feed(hitBy(foe)...)
		}, 0},
		{"a player's and a monster's hit: the player's kill", func(s *spec) {
			s.feed(monster(firstWolf, 20001, botclient.Point{X: 30}))
			s.feed(hitBy(firstWolf)...)
			s.feed(botclient.CharInfo{ObjectID: foe, Name: "GM", PvPFlag: 1, Pos: botclient.Point{X: 30}})
			s.feed(hitBy(foe)...)
		}, 0},
		{"nothing that attacked it", func(*spec) {}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reg := botclient.NewSpotRegistry([]datapack.Spot{{Maker: hereSpot, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 3}}, 1)
			s := fleetBot(t, reg)
			s.stays(2 * time.Minute)
			tt.attack(s)
			s.feed(selfDie)
			v := reg.FleetBar(&reg.Spots()[0], 20, false, s.now)
			if v.Deaths != tt.deaths || v.Stays != 1 {
				t.Errorf("record = %d deaths, %d stays, want %d and 1", v.Deaths, v.Stays, tt.deaths)
			}
		})
	}
}

// The present brain never reads the fleet's bar: a bot picks the spot a record
// bars as it did before the record (PQ11). Not a TestSpec: the new brain reads
// the bar by design (its tests are internal/brain/spots/fleet_test.go), so the
// suite cannot register this one for it (TestBrainRegistration).
func TestPresentBrainIgnoresTheFleetBar(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{spotAt("far", 1500, 18, 22), spotAt("near", 700, 18, 22)}, 1)
	for i := range 12 {
		reg.NoteDeath(1, 20, int32(100+i), 16019, false, specStart)
		reg.NoteStay(1, 20, int32(100+i), 0, specStart)
	}
	if !reg.FleetBar(&reg.Spots()[1], 20, false, specStart.Add(time.Minute)).Barred {
		t.Fatal("the record does not bar the near spot")
	}
	cfg := hunterConfig(t)
	cfg.Spots = reg
	newHunter(t, cfg).walksToSpot(700)
}
