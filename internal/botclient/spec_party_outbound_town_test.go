package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

func init() {
	registerSpecs(TestSpecFollowTakesAGatekeeperShortOfAnOutboundTown)
}

// Features: party, trip.
//
// A bot party's member whose leader is nearest a town no teleport lands in takes
// the gatekeeper, under rule "travel", to the landed town nearest its leader
// instead of leaving the party (#1720).
func TestSpecFollowTakesAGatekeeperShortOfAnOutboundTown(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the trip short of the leader's town is the new brain's only")
	}
	outbound := botclient.Point{X: botclient.TravelDest + 6000}
	cfg := specConfig()
	cfg.Travel = followGate()
	botclient.AddOutboundGate(cfg.Travel, outbound)
	s := followAcrossOf(t, cfg, 5000, botclient.Command{Kind: botclient.CommandJoin, Arg: leaderName}, true)
	s.feed(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: botclient.Point{X: outbound.X - 100}}}})
	start := s.now
	frames := s.followPlay(30*time.Second, false)
	if f, ok := followFirstOn(frames, followGatekeeper); !ok || f.rule != "travel" {
		t.Fatalf("clicked the gatekeeper = %v by rule %q, want true by rule travel", ok, f.rule)
	}
	followWantWithdraw(t, frames, start, false)
	if left := s.d.Bot().Status().PartyLeft; left != "" {
		t.Fatalf("party left %q, want the member kept", left)
	}
}
