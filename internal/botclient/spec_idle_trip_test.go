package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The specs of the idle bot's gatekeeper trip (#1425): a solo bot whose spots
// of its level all fail the fight model, with none under its level window in
// walking reach, takes the gatekeeper to one that fits.

// idleOwnX is where the hunter's own-level spot lies, in walking reach.
const idleOwnX int32 = 700

// idleOwnSpot is a spot of the hunter's level a pack of hard-hitting aggressive
// monsters holds: it fails the model whatever the hunter's margin is.
func idleOwnSpot() datapack.Spot {
	sp := spotAt("own", idleOwnX, 18, 22)
	mob := gearSpotMob(90001, 4000)
	sp.Mobs, sp.Monsters = []datapack.Mob{mob}, []datapack.Mob{mob}
	sp.Aggressive, sp.AggroRange, sp.Area = 6, 600, 4_000_000
	return sp
}

// idleConfig is the hunter on the ground of the trip with spots, its margin
// set so the own-level spot fails the model and a spot with no aggressive
// monster passes.
func idleConfig(t *testing.T, spots ...datapack.Spot) botclient.BrainConfig {
	cfg := hunterConfig(t)
	cfg.Persona.Spots.Margin = 5
	cfg.Spots = botclient.NewSpotRegistry(spots, 1)
	cfg.Nav = botclient.SplitNav(t)
	return cfg
}

// idle is the hunter with the stats the model judges a fight by and adena adena
// under cfg.
func idle(t *testing.T, cfg botclient.BrainConfig, adena int32) *spec {
	t.Helper()
	return idleAs(t, cfg, idleInfo(1000, 200), adena)
}

// idleInfo is the hunter's character with maxHP and pDef, the stats the model
// judges a fight by.
func idleInfo(maxHP, pDef int32) botclient.UserInfo {
	info := hunter()
	info.MaxHP, info.HP, info.PAtk, info.PAtkSpd, info.PDef, info.MDef = maxHP, maxHP, 300, 300, pDef, 100
	info.Accuracy, info.Evasion, info.Critical, info.STR, info.DEX = 100, 30, 40, 40, 30
	return info
}

// idleAs is idle for the character info.
func idleAs(t *testing.T, cfg botclient.BrainConfig, info botclient.UserInfo, adena int32) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(info, itemGained(adenaObj, adenaID, adena))
	return s
}

// travelled reports whether any frame of rule travel plays in d.
func (s *spec) travelled(d time.Duration) bool {
	s.t.Helper()
	for _, f := range s.played(d) {
		if f.Rule == "travel" {
			return true
		}
	}
	return false
}

// Features: trip, spots.
//
// A hunter whose only spot of its level fails the model, with none under its
// level window in walking reach, takes the gatekeeper to a lower one past the
// wall and, landed, walks to it.
func TestSpecIdleTripToALowerSpot(t *testing.T) {
	s := idle(t, idleConfig(t, idleOwnSpot(), spotAt("lower", farSpotX, 5, 8)), 5000)
	s.reachesGatekeeper()
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: landingX}})
	s.want(5*time.Second, "", botwire.ClientAppearing{})
	rule, p := s.next(20 * time.Second)
	move, ok := p.(botwire.ClientMoveBackwardToLocation)
	if rule != "spot" || !ok || move.To.X >= landingX || move.To.X < farSpotX-200 {
		t.Fatalf("frame = rule %q %#v, want a walk to the lower spot", rule, p)
	}
}

// Features: trip, spots.
//
// A lower spot in walking reach is walked to, never taken the gatekeeper past:
// the trip is for a bot with none in reach.
func TestSpecIdleTripNoTripWithALowerSpotInReach(t *testing.T) {
	s := idle(t, idleConfig(t, idleOwnSpot(), spotAt("near", 1000, 3, 6), spotAt("lower", farSpotX, 5, 8)), 5000)
	s.walksToSpot(1000)
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 1000}})
	if s.travelled(4 * time.Minute) {
		t.Fatal("travel frame with a lower spot in walking reach")
	}
}

// Features: trip, spots.
//
// A bot that took the gatekeeper to a lower spot stays there: its own level's
// spot still fails the model, so no trip leads back to it, and the bot asks the
// gatekeeper for nothing more.
func TestSpecIdleTripDoesNotLoop(t *testing.T) {
	s := idle(t, idleConfig(t, idleOwnSpot(), spotAt("lower", farSpotX, 5, 8)), 5000)
	s.reachesGatekeeper()
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: landingX}})
	s.want(5*time.Second, "", botwire.ClientAppearing{})
	s.walksToSpot(farSpotX)
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: farSpotX}})
	if s.travelled(2 * time.Hour) {
		t.Fatal("travel frame after the landing at the lower spot")
	}
}

// Features: trip, spots.
//
// The trip stays inside the travel policy: with less adena than the fare, or a
// fare over the persona's most a trip may cost, the bot does not go to the
// gatekeeper.
func TestSpecIdleTripStaysInThePolicy(t *testing.T) {
	for _, tt := range []struct {
		name     string
		adena    int32
		maxPrice int32
	}{
		{name: "adena short of the fare", adena: 500, maxPrice: 50000},
		{name: "fare over the persona's cap", adena: 5000, maxPrice: 500},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := idleConfig(t, idleOwnSpot(), spotAt("lower", farSpotX, 5, 8))
			cfg.Persona.Travel.MaxPrice = tt.maxPrice
			s := idle(t, cfg, tt.adena)
			if s.travelled(30 * time.Second) {
				t.Fatal("travel frame with the fare out of reach")
			}
		})
	}
}

// Features: trip, spots.
//
// A hunter holding the spot of its level whose pack stops fitting (its stats
// fell) takes the lower trip as any bot with none to claim, and gives the spot
// back: the registry counts none on it and no walk leads to it.
func TestSpecIdleTripGivesBackTheHeldSpot(t *testing.T) {
	cfg := idleConfig(t, idleOwnSpot(), spotAt("lower", farSpotX, 5, 8))
	s := idleAs(t, cfg, idleInfo(100000, 20000), 5000)
	s.walksToSpot(idleOwnX)
	if cfg.Spots.HasRoomFor(0, 1) {
		t.Fatal("the own spot is not claimed with strong stats")
	}
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: idleOwnX}}, idleInfo(1000, 200))
	s.reachesGatekeeper()
	if !cfg.Spots.HasRoomFor(0, 1) {
		t.Fatal("the own spot is still held on the trip")
	}
	for _, f := range s.played(30 * time.Second) {
		if f.Rule == "spot" {
			t.Fatalf("frame of rule spot %q on the trip, want none", f.Rule)
		}
	}
}

// Features: trip, spots.
//
// A hunter that took the gatekeeper to a spot 11 to 20 levels under it claims it
// where it lands, with a spot 4 to 10 levels under it, of higher monsters, in
// reach too, and its later picks stay: it does not climb back to the nearer
// spot, the 8 to 9 deaths an hour the tiers keep out (#1457).
func TestSpecIdleTripClaimsTheTierItWentFor(t *testing.T) {
	cfg := idleConfig(t, idleOwnSpot(), spotAt("best", farSpotX, 5, 8), spotAt("nearer", landingX+100, 12, 15))
	s := idle(t, cfg, 5000)
	s.reachesGatekeeper()
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: landingX}})
	s.want(5*time.Second, "", botwire.ClientAppearing{})
	s.walksToSpot(farSpotX)
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: farSpotX}})
	for _, f := range s.played(5 * time.Minute) {
		if f.Rule == "spot" || f.Rule == "travel" {
			p, err := botwire.DecodeClientPacket(f.Frame)
			t.Fatalf("frame of rule %q (%#v, %v) after the claim, want the bot to stay at the spot it went for", f.Rule, p, err)
		}
	}
	if cfg.Spots.HasRoomFor(1, 1) || !cfg.Spots.HasRoomFor(2, 1) {
		t.Fatal("the registry does not count the bot at the best tier's spot alone")
	}
}
