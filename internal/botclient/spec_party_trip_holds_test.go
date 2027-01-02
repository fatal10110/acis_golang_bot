package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

func init() {
	registerSpecs(TestSpecFollowTakesAGatekeeperToALeaderOffTheNavigation, TestSpecFollowKeepsItsPartyWhileItsLeaderLiesDead,
		TestSpecFollowDeadKeepsItsParty)
}

// farMember is followAcross of a bot party's member on the new brain, its leader
// reported by the town across the wall.
func farMember(t *testing.T, adena int32) *spec {
	t.Helper()
	if !onNewBrain(t) {
		t.Skip("the holds of the trip to a bot leader are the new brain's only")
	}
	return followAcross(t, adena, botclient.Command{Kind: botclient.CommandJoin, Arg: leaderName}, true)
}

// reported is the party window's report of the leader at at.
func reported(at botclient.Point) botclient.PartyMemberPosition {
	return botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: at}}}
}

// leaderAt is the party window's row of the leader at hp.
func leaderAt(hp int32) botclient.PartySmallWindowUpdate {
	m := leaderRow
	m.HP = hp
	return botclient.PartySmallWindowUpdate{Member: m}
}

// Features: party, trip.
//
// A bot party's member whose leader, out of walking reach, is reported off the
// navigation takes the gatekeeper to the town nearest it under rule "travel"
// (#1720): farther than the walking distance nothing is on foot.
func TestSpecFollowTakesAGatekeeperToALeaderOffTheNavigation(t *testing.T) {
	s := farMember(t, 5000)
	s.feed(reported(botclient.Point{X: botclient.TravelDest, Y: 500000}))
	frames := s.followPlay(30*time.Second, false)
	if f, ok := followFirstOn(frames, followGatekeeper); !ok || f.rule != "travel" {
		t.Fatalf("clicked the gatekeeper = %v by rule %q, want true by rule travel", ok, f.rule)
	}
}

// Features: party.
//
// A bot party's member that would leave, short of the fare to its leader's town,
// stays while the leader lies dead and until its place is reported anew after it
// stood up: the place was its corpse's (#1720). The leader still there, it then
// withdraws.
func TestSpecFollowKeepsItsPartyWhileItsLeaderLiesDead(t *testing.T) {
	s := farMember(t, 999)
	s.feed(leaderAt(0))
	start := s.now
	followWantWithdraw(t, s.followPlay(90*time.Second, false), start, false)
	s.feed(leaderAt(100))
	followWantWithdraw(t, s.followPlay(10*time.Second, false), start, false)
	s.feed(reported(botclient.Point{X: botclient.TravelDest + 30}))
	start = s.now
	followWantWithdraw(t, s.followPlay(10*time.Second, false), start, true)
}

// Features: party.
//
// A dead member of a bot party whose leader is by a town its adena does not take
// it to stays in the party, which may raise it: it writes no withdrawal and
// clicks no gatekeeper (#1720).
func TestSpecFollowDeadKeepsItsParty(t *testing.T) {
	for _, adena := range []int32{999, 5000} {
		s := farMember(t, adena)
		s.feed(botclient.Die{ObjectID: selfID})
		start := s.now
		frames := s.followPlay(30*time.Second, false)
		// Rule "dead" writes nothing of a leave while the bot lies dead: the status
		// the organizer reads says whether it left.
		followWantWithdraw(t, frames, start, false)
		for _, f := range frames {
			if a, ok := f.p.(botwire.ClientAction); ok {
				t.Fatalf("dead, clicked %d by rule %q", a.ObjectID, f.rule)
			}
		}
		if left := s.d.Bot().Status().PartyLeft; left != "" {
			t.Fatalf("adena %d, dead: party left %q, want the member kept", adena, left)
		}
	}
}
