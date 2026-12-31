package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

func init() {
	registerSpecs(TestSpecFollowStrandedRecallsByScroll)
}

// Features: party, trip.
//
// A bot party's member whose leader stands by another town, itself farther from
// every gatekeeper than its trip search walks, reads one Scroll of Escape under
// rule "follow" instead of leaving the party at once (#1720). It reads no other
// while the recall is awaited: landed by the gatekeeper it takes the trip under
// rule "travel", and left where it stands it withdraws once the wait is over.
func TestSpecFollowStrandedRecallsByScroll(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the recall of a stranded member is the new brain's only")
	}
	const wait = 30 * time.Second // the recall is awaited this long
	for _, tc := range []struct {
		name  string
		lands bool
	}{
		{"no cast answers it", false},
		{"it lands by the gatekeeper", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Persona.Spots.MaxTravel = 1000 // the gatekeeper stands 2000 away
			s := followAcrossOf(t, cfg, 5000, botclient.Command{Kind: botclient.CommandJoin, Arg: leaderName}, true,
				itemGained(scrollEscapeObj, scrollEscape, 2))
			var read time.Time
			// scrolls are the reads of the scroll among frames, each under rule "follow".
			scrolls := func(frames []followFrame) (n int) {
				for _, f := range frames {
					if p, ok := f.p.(botwire.ClientUseItem); !ok || p.ObjectID != scrollEscapeObj {
						continue
					}
					if f.rule != "follow" {
						t.Fatalf("read the scroll by rule %q, want follow", f.rule)
					}
					read, n = f.at, n+1
				}
				return n
			}
			before := s.followPlay(10*time.Second, false)
			if n := scrolls(before); n != 1 {
				t.Fatalf("read the scroll %d times, want once", n)
			}
			followWantWithdraw(t, before, read, false)
			if _, ok := followFirstOn(before, followGatekeeper); ok {
				t.Fatal("clicked the gatekeeper out of its reach")
			}
			if tc.lands {
				s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 1900}},
					botclient.NPCInfo{ObjectID: followGatekeeper, NPCID: 30006, Pos: botclient.Point{X: 2000}},
					botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: botclient.Point{X: botclient.TravelDest + 30}}}})
			}
			asked := read
			after := s.followPlay(wait+10*time.Second, false)
			if n := scrolls(after); n != 0 {
				t.Fatalf("read the scroll %d more times, want one a stranding", n)
			}
			if tc.lands {
				if f, ok := followFirstOn(after, followGatekeeper); !ok || f.rule != "travel" {
					t.Fatalf("clicked the gatekeeper = %v by rule %q, want true by rule travel", ok, f.rule)
				}
				followWantWithdraw(t, after, asked, false)
				return
			}
			var left time.Time
			for _, f := range after {
				if _, ok := f.p.(botwire.ClientRequestWithdrawParty); ok {
					if f.rule != "command" {
						t.Fatalf("withdrew by rule %q, want command", f.rule)
					}
					left = f.at
				}
			}
			if d := left.Sub(asked); d < wait || d > wait+5*time.Second {
				t.Fatalf("withdrew %s after the read, want once its wait of %s is over", d, wait)
			}
		})
	}
}
