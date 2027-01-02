package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestNewBrainSpecsDemandClaimByGatekeeper is on the new brain alone (#1769), which its name's
// prefix makes it run on: the present brain walks a demand claim from where it stands, so it is no
// TestSpec of both.
//
// A Scavenger that takes a demand claim far off walks to the gatekeeper, asks for the teleport
// that lands it by the spot, and rule "spot" walks from the landing, the want claimed all along.
func TestNewBrainSpecsDemandClaimByGatekeeper(t *testing.T) {
	m := botclient.DemandTripTravel()
	r := demandBoard(m)
	s := newSpec(t, demandConfig(t, 32, r, m))
	s.enter(demandSelf(34), knows(botclient.SkillSpoil, botclient.SkillSweeper), itemGained(adenaObj, adenaID, 5000))
	claimed := func(when string) {
		t.Helper()
		if got := botclient.BoardWantClaims(r, botclient.DemandScroll, s.now); len(got) != 1 {
			t.Fatalf("want claims %v %s, want the bot's", got, when)
		}
	}

	s.reachesGatekeeper()
	claimed("at the asked teleport")

	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: demandTurekX - 400}})
	s.want(5*time.Second, "", botwire.ClientAppearing{})
	claimed("on landing")
	// The next frame is rule "spot"'s walk on to the Turek spot, from the landing.
	s.walksPast(demandTurekX)
	claimed("on the walk from the landing")
}
