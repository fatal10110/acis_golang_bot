package botclient_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of the hunter's gatekeeper trip.

// The gatekeeper of the specs' map, the adena template and object, and where
// the gatekeeper's destination and the spot near it lie, past the wall.
const (
	keeperID   int32 = 0x20000020
	adenaID    int32 = 57
	adenaObj   int32 = 0x30000060
	landingX   int32 = 9000
	farSpotX   int32 = 8700
	teleportTo       = 2
)

// The steps of the trip, each taking it on from the one before: the leg to
// the gatekeeper, the talk that opens its page, the list link and the
// destination link.
func (s *spec) walksToKeeper() {
	s.t.Helper()
	rule, p := s.next(10 * time.Second)
	if _, ok := p.(botwire.ClientMoveBackwardToLocation); rule != "travel" || !ok {
		s.t.Fatalf("frame = rule %q %#v, want the leg to the gatekeeper", rule, p)
	}
}

func (s *spec) talksToKeeper() {
	s.t.Helper()
	at := botclient.Point{X: 1900}
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: at},
		botclient.NPCInfo{ObjectID: keeperID, NPCID: botclient.GatekeeperNPC, Pos: botclient.Point{X: 2000}})
	click := botwire.ClientAction{ObjectID: keeperID, Origin: botwire.Point{X: 1900}}
	s.want(5*time.Second, "travel", click)
	s.feed(botclient.MyTargetSelected{ObjectID: keeperID})
	s.want(5*time.Second, "travel", click)
}

// keeperBypass is the bypass of the gatekeeper's link to.
func keeperBypass(to string) botwire.ClientRequestBypassToServer {
	return botwire.ClientRequestBypassToServer{Command: "npc_" + strconv.Itoa(int(keeperID)) + "_" + to}
}

func (s *spec) asksKeeperList() {
	s.t.Helper()
	s.feed(botclient.NpcHtmlMessage{ObjectID: keeperID, HTML: botclient.GatekeeperPage(keeperID)})
	s.want(5*time.Second, "travel", keeperBypass("teleport_request"))
}

func (s *spec) asksKeeperTeleport() {
	s.t.Helper()
	s.feed(botclient.NpcHtmlMessage{ObjectID: keeperID, HTML: botclient.GatekeeperList(keeperID, teleportTo)})
	s.want(5*time.Second, "travel", keeperBypass("teleport "+strconv.Itoa(teleportTo)))
}

// reachesGatekeeper takes the trip up to the asked teleport.
func (s *spec) reachesGatekeeper() {
	s.t.Helper()
	s.walksToKeeper()
	s.talksToKeeper()
	s.asksKeeperList()
	s.asksKeeperTeleport()
}

// keeperConfig is the hunter's configuration on the ground of the trip.
func keeperConfig(t *testing.T) botclient.BrainConfig {
	cfg := onSpots(t, spotAt("low", 1000, 3, 6), spotAt("far", farSpotX, 18, 22))
	cfg.Nav = botclient.SplitNav(t)
	return cfg
}

// tripping is a hunter with adena adena whose only fitting spot lies past a
// wall, by the gatekeeper's destination.
func tripping(t *testing.T, adena int32) *spec {
	t.Helper()
	return newHunter(t, keeperConfig(t), itemGained(adenaObj, adenaID, adena))
}

// Features: gatekeeper trip, spots.
//
// A hunter whose fitting spot is out of walking reach pays a gatekeeper to
// take it near: it walks to the gatekeeper, talks, follows the two links and,
// landed, walks to the spot.
func TestSpecHunterTripToItsSpot(t *testing.T) {
	s := tripping(t, 5000)
	s.reachesGatekeeper()
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: landingX}})
	s.want(5*time.Second, "", botwire.ClientAppearing{})
	rule, p := s.next(20 * time.Second)
	move, ok := p.(botwire.ClientMoveBackwardToLocation)
	if rule != "spot" || !ok || move.To.X >= landingX || move.To.X < farSpotX-200 {
		t.Fatalf("frame = rule %q %#v, want a walk to the spot", rule, p)
	}
}

// Features: gatekeeper trip.
//
// A hunter that cannot pay the gatekeeper does not go to it.
func TestSpecHunterTripNeedsTheFare(t *testing.T) {
	s := tripping(t, 500)
	for _, f := range s.played(30 * time.Second) {
		if f.Rule == "travel" {
			t.Fatalf("travel frame %x with 500 adena of a 1000 fare", f.Frame)
		}
	}
}

// Features: gatekeeper trip.
//
// A gatekeeper that takes the link and teleports no one is left alone.
func TestSpecHunterTripGivesUp(t *testing.T) {
	s := tripping(t, 5000)
	s.reachesGatekeeper()
	s.quiet(9 * time.Second)
	for _, f := range s.played(time.Minute) {
		if f.Rule == "travel" {
			t.Fatalf("travel frame %x after the refusal", f.Frame)
		}
	}
}
