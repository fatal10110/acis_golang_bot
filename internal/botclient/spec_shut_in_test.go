package botclient_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The specs of a bot shut in by closed doors (#1622, docs/walking.md "Shut
// in by closed doors"): a hunter in a walled room whose door is closed, its
// spots outside along the X axis.

// shutSpots are n spots outside the room, gap apart.
func shutSpots(n int, gap int32) []datapack.Spot {
	spots := make([]datapack.Spot, n)
	for i := range spots {
		spots[i] = spotAt(fmt.Sprintf("out%d", i), 1200+int32(i)*gap, 18, 22)
	}
	return spots
}

// shutHunter is the hunter in the room on the ground of spots, entering with
// self and burst.
func shutHunter(t *testing.T, open bool, spots []datapack.Spot, self botclient.UserInfo, burst ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, shutConfig(t, open, spots))
	s.enter(append([]botclient.Event{self}, burst...)...)
	return s
}

// shutConfig is the hunter's configuration in the room on the ground of
// spots.
func shutConfig(t *testing.T, open bool, spots []datapack.Spot) botclient.BrainConfig {
	t.Helper()
	cfg := onSpots(t, spots...)
	cfg.Nav = botclient.FixtureShutNav(t, open)
	return cfg
}

// doorUnstuck is the frame of the user command /unstuck.
var doorUnstuck = botwire.ClientRequestUserCommand{ID: 52}

// Features: spots.
//
// A hunter whose walks to six spots in a row end for the closed door asks
// /unstuck. Five such spots, one asked again every time its wait is over, or
// several within 1000 units of each other ask nothing.
func TestSpecShutInByDoorsAsksUnstuck(t *testing.T) {
	for _, tt := range []struct {
		name  string
		spots []datapack.Spot
		asks  bool
	}{
		{name: "six spots behind the door", spots: shutSpots(6, 1100), asks: true},
		{name: "five spots behind the door", spots: shutSpots(5, 1100)},
		{name: "one spot behind the door", spots: shutSpots(1, 1100)},
		{name: "spots close together", spots: shutSpots(8, 100)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := shutHunter(t, false, tt.spots, hunter())
			if tt.asks {
				s.want(3*time.Minute, "spot", doorUnstuck)
				return
			}
			if got := countFrames[botwire.ClientRequestUserCommand](s.framesFor(10 * time.Minute)); got != 0 {
				t.Fatalf("%d asks of /unstuck within ten minutes, want none", got)
			}
		})
	}
}

// Features: spots.
//
// With the door open the same hunter walks to its spot.
func TestSpecShutInDoorOpenWalks(t *testing.T) {
	s := shutHunter(t, true, shutSpots(6, 1100), hunter())
	s.walksToSpot(1200)
}

// Features: spots.
//
// The breaker of /unstuck bounds a hunter that the command does not get out:
// three asks in ten minutes.
func TestSpecShutInAsksUnderTheBreaker(t *testing.T) {
	s := shutHunter(t, false, shutSpots(6, 1100), hunter())
	s.want(3*time.Minute, "spot", doorUnstuck)
	if got := countFrames[botwire.ClientRequestUserCommand](s.framesFor(9 * time.Minute)); got != 2 {
		t.Fatalf("%d more asks within nine minutes of the first, want 2", got)
	}
}

// Features: spots, party.
//
// A member of a party does not leave its place, and neither does a bot whose
// clan holds a clan hall. The party's leader and the member of a clan with no
// hall ask.
func TestSpecShutInKeepsItsPlace(t *testing.T) {
	clanSelf := hunter()
	clanSelf.ClanID = siegeSpecClan
	clan := func(hall int32) botclient.Event {
		return botclient.PledgeShowMemberListAll{ClanID: siegeSpecClan, Name: "Keepers", Leader: "Abel", ClanHallID: hall}
	}
	party := func(leader int32) botclient.Event {
		return botclient.PartySmallWindowAll{LeaderID: leader, Members: []botclient.PartyMember{member(abelID, "Abel")}}
	}
	for _, tt := range []struct {
		name  string
		self  botclient.UserInfo
		event botclient.Event
		asks  bool
	}{
		{name: "a member of a party", self: hunter(), event: party(abelID)},
		{name: "the leader of a party", self: hunter(), event: party(selfID), asks: true},
		{name: "a clan with a hall", self: clanSelf, event: clan(63)},
		{name: "a clan with no hall", self: clanSelf, event: clan(0), asks: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := shutHunter(t, false, shutSpots(6, 1100), tt.self, tt.event)
			asked := 0
			for _, p := range s.framesFor(5 * time.Minute) {
				if p == botwire.ClientPacket(doorUnstuck) {
					asked++
				}
			}
			if (asked > 0) != tt.asks {
				t.Fatalf("%d asks of /unstuck, want any: %t", asked, tt.asks)
			}
		})
	}
}

// Features: spots, siege.
//
// A bot taking part in its clan's siege does not leave its place; one with
// Siege mode off asks.
func TestSpecShutInSiegeKeepsItsPlace(t *testing.T) {
	for _, tt := range []struct {
		name  string
		siege bool
		asks  bool
	}{
		{name: "taking part", siege: true},
		{name: "Siege mode off", asks: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := shutConfig(t, false, shutSpots(6, 1100))
			cfg.Persona.PvP = botclient.PvPPolicy{Siege: tt.siege}
			self := hunter()
			self.ClanID = siegeSpecClan
			attacker := self
			attacker.Relation = botwire.UserRelationSiegeAttacker
			s := newSpec(t, cfg)
			// The siege state comes with a UserInfo that changes it.
			s.enter(self)
			s.feed(attacker)
			got := countFrames[botwire.ClientRequestUserCommand](s.framesFor(5 * time.Minute))
			if (got > 0) != tt.asks {
				t.Fatalf("%d asks of /unstuck, want any: %t", got, tt.asks)
			}
		})
	}
}
