package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Features: party.
//
// #1225: a member of a player's party out of town whose leader teleported to a
// town recalls after it only when its own recall lands where the leader did. The
// server's Scroll of Escape and /unstuck are both RECALL skills with the same
// destination (restartpoint.Resolver.Town: the restart point of the region the
// bot stands in), so neither takes a member to a leader's town that is not its
// own restart town: it follows by the leader's position reports (a walk, or a
// gatekeeper trip) instead, and the leader-loss rule's own wait runs.
//
// The place is the Turek spot of #1077: nearest Gludin, restart town Gludio.
func TestSpecFollowRecallsOnlyToItsOwnEscapeTown(t *testing.T) {
	for _, tc := range []struct {
		name   string
		scroll bool
		land   botclient.Point
		recall string // "scroll", "unstuck" or ""
	}{
		{"a scroll, the leader lands in the restart town", true, gludioGK, "scroll"},
		{"a scroll, the leader lands in the nearest town", true, gludinGK, ""},
		{"no scroll, the leader lands in the restart town", false, gludioGK, "unstuck"},
		{"no scroll, the leader lands in the nearest town", false, gludinGK, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Nav = botclient.FixtureFlatNav(t, turek, followLeaderAt(turek).Pos, gludioSpawn, gludioGK, gludinGK)
			cfg.Travel = turekMap(gludinGK)
			s := newSpec(t, cfg)
			self := me(0, 20, 0)
			self.Pos = turek
			burst := []botclient.Event{self, followLeaderAt(turek)}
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
		})
	}
}
