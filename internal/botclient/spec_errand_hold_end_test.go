package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// holdEnd is one way the hold of a visit ends: what happens to the member's
// visit while it holds the member in its leader's town.
type holdEnd struct {
	name string
	// happen is what happens, the visit under way and its member held.
	happen func(s *spec)
	// leaves is set for the leader's leaving: the member walks to no slot behind a
	// leader out of reach, so the visit's silence is what shows the hold ended.
	leaves bool
	// fresh is set when the visit is over and the leader is back in town: what the
	// visit writes next starts a visit (a click on the NPC), it does not carry on
	// with a page of the one that ended.
	fresh bool
}

// specErrandHoldEnds is the hold of an errand that runs below rule "follow" ending
// with the visit (#1519, the owner's answers of 2026-12-24): a member of a player's
// party in its leader's town holds there while the visit is under way (the new
// brain; the present brain ends the visit and the member follows at once), and
// walks after its leader once the visit is over, whichever way it ended: with its
// last step done, given up, the leader gone, or the bot with karma. On the new
// brain the member walks after its leader only once the visit's rule has written its
// last frame, and it never stays in town for good.
func specErrandHoldEnds(t *testing.T, row errandRow, ends []holdEnd) {
	t.Helper()
	for _, tc := range ends {
		t.Run(row.name+"/"+tc.name, func(t *testing.T) {
			s := row.asMember(t, botclient.Point{X: 600})
			if got := s.rulesFor(2 * time.Second)["follow"] > 0; got != !onNewBrain(t) {
				t.Fatalf("walked after its leader during the visit = %v, want %v", got, !onNewBrain(t))
			}
			tc.happen(s)
			if tc.leaves {
				s.rulesFor(2 * time.Second)
				rules := s.rulesFor(time.Minute)
				if rules[row.name] != 0 {
					t.Errorf("the visit wrote %d frames after the leader left town, want it dropped", rules[row.name])
				}
				return
			}
			if tc.fresh {
				for _, f := range s.played(time.Minute) {
					if f.Rule != row.name {
						continue
					}
					p, err := botwire.DecodeClientPacket(f.Frame)
					if _, click := p.(botwire.ClientAction); err != nil || !click {
						t.Errorf("the visit's first frame after the leader came back is %T (%v), want a click that starts a visit: its page outlived the leader's leaving", p, err)
					}
					break
				}
				return
			}
			var followed, visited time.Time
			for range 4 * 12 {
				for _, f := range s.played(5 * time.Second) {
					switch f.Rule {
					case "follow":
						if followed.IsZero() {
							followed = f.At
						}
					case row.name:
						visited = f.At
					}
				}
			}
			if followed.IsZero() {
				t.Fatal("the member never walked after its leader: the hold outlasted the visit")
			}
			if onNewBrain(t) && visited.After(followed) {
				t.Errorf("the member walked after its leader at %v while the visit wrote a frame at %v", followed, visited)
			}
		})
	}
}

// karmic is self with karma, as the server's UserInfo tells it.
func karmic(self botclient.UserInfo) botclient.UserInfo {
	self.Karma = 100
	return self
}

// Features: kernel, newbie, party.
//
// The hold of the Newbie Guide visit ends with the visit: the buff link sent, the
// guide silent until the visit gives up, the leader gone from town, the bot with
// karma.
func TestSpecErrandHoldEndsNewbie(t *testing.T) {
	specErrandHoldEnds(t, newbieRow, []holdEnd{
		{"buff link", func(s *spec) { s.feed(guidePageOf(guideID)) }, false, false},
		{"given up", func(*spec) {}, false, false},
		{"leader leaves", func(s *spec) { s.leaderLeaves() }, true, false},
		{"page opens after the leader left", func(s *spec) {
			s.leaderLeaves()
			s.rulesFor(2 * time.Second)
			s.feed(guidePageOf(guideID))
			s.rulesFor(2 * time.Second)
			s.leaderReturns(botclient.Point{X: 600})
		}, false, true},
		{"karma", func(s *spec) { s.feed(karmic(me(0, 8, 0))) }, false, false},
	})
}

// Features: kernel, sevensigns, party.
//
// The hold of the Seven Signs visit ends with the visit: the priestess silent until
// the visit gives up, a link she never answers, the leader gone from town, the bot
// with karma.
func TestSpecErrandHoldEndsSigns(t *testing.T) {
	specErrandHoldEnds(t, signsRow, []holdEnd{
		{"given up", func(*spec) {}, false, false},
		{"link unanswered", func(s *spec) { s.priestPage(botclient.SignsGreetingPage) }, false, false},
		{"leader leaves", func(s *spec) { s.leaderLeaves() }, true, false},
		{"page opens after the leader left", func(s *spec) {
			s.leaderLeaves()
			s.rulesFor(2 * time.Second)
			s.priestPage(botclient.SignsGreetingPage)
			s.rulesFor(2 * time.Second)
			s.leaderReturns(botclient.Point{X: 600})
		}, false, true},
		{"karma", func(s *spec) { s.feed(karmic(me(1, 40, 0))) }, false, false},
	})
}

// Features: kernel, newbie, sevensigns, party.
//
// While a visit below rule "follow" holds a member of a player's party in its
// leader's town, only the visit's rule and rule "follow" write frames, the
// decision in which the visit gives up included: no rule below follow (idle, with
// a persona that always drifts, the spots, the farm, the trip, the goal, the other
// visit) takes the turn and walks the member off before the visit is over. On the
// new brain; the present brain ends the visit and the member follows at once.
func TestSpecErrandHoldKeepsTheRowsBelow(t *testing.T) {
	for _, row := range []errandRow{newbieRow, signsRow} {
		t.Run(row.name, func(t *testing.T) {
			if !onNewBrain(t) {
				t.Skip("the present brain ends the visit of a member of a player's party")
			}
			held := row
			held.config = func(t *testing.T) botclient.BrainConfig {
				cfg := row.config(t)
				cfg.Persona.IdleChance = 1
				return cfg
			}
			s := held.asMember(t, botclient.Point{X: 600})
			var after map[string]int
			for range 4 * 12 {
				after = s.rulesFor(5 * time.Second)
				for rule, n := range after {
					if rule != row.name && rule != "follow" && n > 0 {
						t.Fatalf("rule %q wrote %d frames while the visit held the member", rule, n)
					}
				}
			}
		})
	}
}
