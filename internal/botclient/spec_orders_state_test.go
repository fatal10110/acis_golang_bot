package botclient_test

// The orders around what the applied world holds (docs/brain-orders.md).

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Features: war targets, combat.
//
// A war mark ends with the bot's own clan, which is read from the applied
// world: the event that changes the clan is the one that drops the mark.
func TestSpecOrderPvPAfterApply(t *testing.T) {
	const foe int32 = 0x10000005
	pvp, travel := botclient.FixtureHunt(t)
	cfg := specConfig()
	cfg.Persona.PvP, cfg.Travel = pvp, travel
	cfg.Persona.PvP.FightWar = true
	self := me(0, 20, 0)
	self.ClanID = 7
	self.PAtk, self.PDef, self.MAtk, self.MDef, self.PAtkSpd, self.CastSpd = 300, 300, 100, 300, 300, 333
	self.Accuracy, self.Evasion, self.Critical, self.MaxCP, self.CP = 40, 40, 40, 100, 100
	enemy := botclient.CharInfo{ObjectID: foe, Name: "foe", ClanID: 9, Pos: botclient.Point{Y: 300}, RunSpeed: 124, Running: true, CollisionRadius: 9}
	war := botclient.RelationChanged{ObjectID: foe, Relation: botwire.RelationMutualWar | botwire.RelationOneSidedWar}
	left := self
	left.ClanID = 0
	for _, tt := range []struct {
		name  string
		evs   []botclient.Event
		fight bool
	}{
		{name: "at war", evs: []botclient.Event{enemy, war}, fight: true},
		{name: "left the clan", evs: []botclient.Event{enemy, war, left}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSpec(t, cfg)
			s.enter(self)
			s.feed(tt.evs...)
			if got := actsOn(s.framesFor(10*time.Second), foe); got != tt.fight {
				t.Fatalf("hunted %v, want %v", got, tt.fight)
			}
		})
	}
}

// Features: gatekeeper trip, supply trip.
//
// A supply trip home is over, as an arrival in town, on the landing of its
// own gatekeeper: that is told by the trip still standing, before the
// landing ends it.
func TestSpecOrderGatekeeperFlagBeforeTripEnd(t *testing.T) {
	arrivals := 0
	cfg := supplyConfig(t)
	cfg.Persona.Supply.InTown = func(*botclient.World) { arrivals++ }
	s := newSpec(t, cfg)
	s.arrivesByGatekeeper()
	if arrivals != 1 {
		t.Fatalf("%d arrivals in town, want 1", arrivals)
	}
}

// supplyConfig is a bot whose supply trip home only a gatekeeper makes
// (botclient.FixtureGateTrip).
func supplyConfig(t *testing.T) botclient.BrainConfig {
	cfg := specConfig()
	cfg.Nav, cfg.Travel, cfg.Spots = botclient.FixtureGateTrip(t)
	cfg.Persona.Potions = []int32{botclient.LesserPotion}
	return cfg
}

// supplyGK is the gatekeeper of a supply trip's history.
const supplyGK int32 = 0x20000009

// arrivesByGatekeeper enters a supplyConfig bot with extra and plays its
// supply trip home: its potions run out, it walks to the gatekeeper, takes
// the link to the town and lands there. Its steps are one each below, for a
// spec that stops partway.
func (s *spec) arrivesByGatekeeper(extra ...botclient.Event) {
	s.t.Helper()
	s.runsOutOfPotions(extra...)
	s.asksGatekeeperList()
	s.asksGatekeeperTown()
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: botclient.TravelDest}})
}

// runsOutOfPotions enters a supplyConfig bot with extra at its spot, where
// its potions run out: its supply trip starts.
func (s *spec) runsOutOfPotions(extra ...botclient.Event) {
	s.t.Helper()
	const potion, adena int32 = 0x30000001, 0x30000002
	self := me(0, 5, 0)
	self.Pos, self.MaxLoad = botclient.GateFrom, 100000
	s.enter(append([]botclient.Event{self, itemGained(adena, 57, 5000), itemGained(potion, botclient.LesserPotion, 20)}, extra...)...)
	s.framesFor(time.Minute)
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: potion, TemplateID: botclient.LesserPotion}}}})
}

// asksGatekeeperList walks the supply trip to its gatekeeper, talks to it and
// takes its page's link to the destinations.
func (s *spec) asksGatekeeperList() {
	s.t.Helper()
	s.walksTo(botwire.ClientMoveBackwardToLocation{}, func(at botclient.Point) bool { return at.X < 2200 })
	s.feed(botclient.NPCInfo{ObjectID: supplyGK, NPCID: botclient.GateNPC, Pos: botclient.Point{X: 2000}})
	s.until(time.Minute, botwire.ClientAction{})
	s.feed(botclient.MyTargetSelected{ObjectID: supplyGK})
	s.until(time.Minute, botwire.ClientAction{})
	s.feed(botclient.NpcHtmlMessage{ObjectID: supplyGK, HTML: botclient.GatekeeperPage(supplyGK)})
	s.until(time.Minute, botwire.ClientRequestBypassToServer{})
}

// asksGatekeeperTown takes the destination of the trip's town from the
// gatekeeper's list.
func (s *spec) asksGatekeeperTown() {
	s.t.Helper()
	s.feed(botclient.NpcHtmlMessage{ObjectID: supplyGK, HTML: botclient.GatekeeperList(supplyGK, 2)})
	s.until(time.Minute, botwire.ClientRequestBypassToServer{})
}

// until plays s on to the next frame of want's type, and fails the spec when
// none comes within the bound.
func (s *spec) until(within time.Duration, want botwire.ClientPacket) botwire.ClientPacket {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		if _, p := s.next(deadline.Sub(s.now)); reflect.TypeOf(p) == reflect.TypeOf(want) {
			return p
		}
	}
}

// walksTo answers each walk of the bot as the server does, the bot at the
// walk's destination, until it stands where arrived says.
func (s *spec) walksTo(walk botwire.ClientMoveBackwardToLocation, arrived func(botclient.Point) bool) {
	s.t.Helper()
	for range 50 {
		p := s.until(time.Minute, walk).(botwire.ClientMoveBackwardToLocation)
		s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(p.Origin), Dest: botclient.Point(p.To)})
		if arrived(botclient.Point(p.To)) {
			return
		}
	}
	s.t.Fatal("the bot did not arrive")
}
