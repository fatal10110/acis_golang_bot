package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Features: party, trip.
//
// #1225: a member of a player's party out of town whose leader teleported to a
// town reads its Scroll of Escape to follow only when its own recall lands where
// the leader did. The server's Scroll of Escape and /unstuck are both RECALL
// skills with the same destination (restartpoint.Resolver.Town: the restart point
// of the region the bot stands in), so a member whose restart town is not the
// leader's takes the way it takes with no scroll: /unstuck, to its own town, and
// from there the gatekeeper to the leader's town (rule "travel"), the trip a
// member in the field never plans.
//
// The place is the Turek spot of #1077: nearest Gludin, restart town Gludio.
func TestSpecFollowRecallsOnlyToItsOwnEscapeTown(t *testing.T) {
	for _, tc := range []struct {
		name   string
		scroll bool
		land   botclient.Point
		recall string // "scroll" or "unstuck"
		trip   bool   // the gatekeeper to the leader's town follows the landing
	}{
		{"a scroll, the leader lands in the restart town", true, gludioGK, "scroll", false},
		{"a scroll, the leader lands in the nearest town", true, gludinGK, "unstuck", true},
		{"no scroll, the leader lands in the restart town", false, gludioGK, "unstuck", false},
		{"no scroll, the leader lands in the nearest town", false, gludinGK, "unstuck", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Nav = botclient.FixtureFlatNav(t, turek, followLeaderAt(turek).Pos, gludioSpawn, gludioGK, gludinGK)
			cfg.Travel = turekMap(gludinGK)
			s := newSpec(t, cfg)
			self := me(0, 20, 0)
			self.Pos = turek
			burst := []botclient.Event{self, followLeaderAt(turek), itemGained(0x30000009, followAdena, 5000)}
			if tc.scroll {
				burst = append(burst, itemGained(scrollEscapeObj, scrollEscape, 2))
			}
			s.enter(burst...)
			s.feed(botclient.AskJoinParty{Requester: leaderName})
			s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
			s.feed(joinedBy)
			s.followPlay(20*time.Second, true)
			jump := s.now
			s.feed(botclient.TeleportToLocation{ObjectID: leaderID, Pos: tc.land}, botclient.DeleteObject{ObjectID: leaderID})
			var got string
			for _, f := range s.followPlay(15*time.Second, false) {
				switch p := f.p.(type) {
				case botwire.ClientUseItem:
					if p.ObjectID == scrollEscapeObj {
						got = "scroll"
					}
				case botwire.ClientRequestUserCommand:
					if p.ID == unstuck {
						got = "unstuck"
					}
				default:
					continue
				}
				if f.rule != "leader" {
					t.Fatalf("frame %#v written by rule %q, want leader", f.p, f.rule)
				}
				if d := f.at.Sub(jump); d < 2*time.Second {
					t.Fatalf("recalled %s after the jump, want two seconds at least", d)
				}
			}
			if got != tc.recall {
				t.Fatalf("recalled by %q, want %q", got, tc.recall)
			}
			if !tc.trip {
				return
			}
			// The recall lands the member in Gludio, beside its gatekeeper; its
			// leader's report says Gludin, out of walking reach.
			s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: gludioSpawn},
				botclient.NPCInfo{ObjectID: followGatekeeper, NPCID: botclient.GatekeeperNPC, Pos: gludioGK},
				botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: tc.land}}})
			f, clicked := followFirstOn(s.followPlay(2*time.Minute, true), followGatekeeper)
			if !clicked || f.rule != "travel" {
				t.Fatalf("clicked the gatekeeper = %v by rule %q, want true by rule travel", clicked, f.rule)
			}
		})
	}
}
