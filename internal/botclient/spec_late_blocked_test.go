package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Features: kernel, party.
//
// The bot's process stalls with a walk segment unanswered (#1274), and the
// second segment goes out after the watchdog gave the first up. The server
// took the first click, answered it and blocked its walk, then took the
// second (#1309): its blocked correction (a move whose origin is its
// destination) reaches the bot before the second segment's own answer and is
// the first segment's, charged to it. The second segment goes on waiting for
// its answer; the correction of a stop where the second one started cannot be
// told from the second's own.
func TestSpecLateBlockedCorrectionOfAGivenUpSegment(t *testing.T) {
	tests := []struct {
		name string
		// stop is where the server's correction stands.
		stop func(first, second botwire.ClientMoveBackwardToLocation) botclient.Point
		// blocked is the count of nav_blocked_total; waits is whether the
		// second segment still waits for its answer.
		blocked uint64
		waits   bool
	}{
		{
			name: "short of the first segment's end: the first's",
			stop: func(first, _ botwire.ClientMoveBackwardToLocation) botclient.Point {
				return halfway(first.Origin, first.To)
			},
			blocked: 1,
			waits:   true,
		},
		{
			name:  "at the first segment's end: its arrival, nothing to charge",
			stop:  func(first, _ botwire.ClientMoveBackwardToLocation) botclient.Point { return first.To },
			waits: true,
		},
		{
			name:    "where the second segment started: the second's",
			stop:    func(_, second botwire.ClientMoveBackwardToLocation) botclient.Point { return second.Origin },
			blocked: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reg := botmetrics.NewRegistry()
			s, first, second := givenUpSegment(t, reg)
			s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: first.Origin, Dest: first.To})
			stop := tt.stop(first, second)
			s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: stop, Dest: stop})
			frames := s.framesFor(time.Second)
			if waits := len(frames) == 0; waits != tt.waits {
				t.Errorf("second segment waits for its answer %v (frames %#v), want %v", waits, frames, tt.waits)
			}
			if tt.waits {
				s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: second.Origin, Dest: second.To})
			}
			if got := reg.Collect(s.now); got.NavBlocked != tt.blocked || got.NavDesync != 0 {
				t.Errorf("nav_blocked_total %d, nav_desync_total %d, want %d, 0", got.NavBlocked, got.NavDesync, tt.blocked)
			}
		})
	}
}

// halfway is the point midway between a and b.
func halfway(a, b botclient.Point) botclient.Point {
	return botclient.Point{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2, Z: (a.Z + b.Z) / 2}
}

// Features: kernel, party, combat.
//
// A party member follows its leader, a monster hits it and it attacks, then
// the monster dies and the walk clicks again, all before the server answers
// anything (#1309). The server took the attack's click first, so what it
// sends for it reaches the bot ahead of the segment's answer: the attack
// approach's blocked correction, away from where the segment started, is no
// blocked stop of the segment, which goes on waiting for its answer. A
// correction where the segment started cannot be told from its own: charged
// to it.
func TestSpecForeignBlockedCorrectionBeforeASegmentsAnswer(t *testing.T) {
	tests := []struct {
		name string
		// stop is where the server's correction stands, given the segment.
		stop func(second botwire.ClientMoveBackwardToLocation) botclient.Point
		// blocked is the count of nav_blocked_total; waits is whether the
		// segment still waits for its answer.
		blocked uint64
		waits   bool
	}{
		{
			name: "away from where the segment started: the attack's",
			stop: func(second botwire.ClientMoveBackwardToLocation) botclient.Point {
				return halfway(second.Origin, botclient.Point{X: -300, Y: 300})
			},
			waits: true,
		},
		{
			name:    "where the segment started: the segment's",
			stop:    func(second botwire.ClientMoveBackwardToLocation) botclient.Point { return second.Origin },
			blocked: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reg := botmetrics.NewRegistry()
			cfg := specConfig()
			cfg.Nav, cfg.Metrics = botclient.FixtureNav(t), reg.NewBot()
			s := newSpec(t, cfg)
			s.enter(me(0, 20, 0), leader, monster(firstWolf, 20001, botclient.Point{X: -300, Y: 300}))
			s.feed(botclient.AskJoinParty{Requester: leaderName})
			s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
			s.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}})
			s.feed(botclient.MoveToLocation{ObjectID: leaderID, Origin: leader.Pos, Dest: botclient.Point{X: 1500}})
			s.until(10*time.Second, botwire.ClientMoveBackwardToLocation{})
			s.feed(hitBy(firstWolf)...)
			s.want(firstSoon, "attacked", botwire.ClientAction{ObjectID: firstWolf}) // selects it
			s.feed(botclient.MyTargetSelected{ObjectID: firstWolf})
			s.want(firstSoon, "attacked", botwire.ClientAction{ObjectID: firstWolf}) // attacks it
			s.feed(botclient.Die{ObjectID: firstWolf}, botclient.AutoAttackStop{ObjectID: selfID},
				botclient.MoveToLocation{ObjectID: leaderID, Origin: botclient.Point{X: 900}, Dest: botclient.Point{X: 1500}}, vitals(100, 100))
			second := s.until(firstSoon, botwire.ClientMoveBackwardToLocation{}).(botwire.ClientMoveBackwardToLocation)

			stop := tt.stop(second)
			s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: stop, Dest: stop})
			frames := s.framesFor(time.Second)
			if waits := len(frames) == 0; waits != tt.waits {
				t.Errorf("segment waits for its answer %v (frames %#v), want %v", waits, frames, tt.waits)
			}
			if got := reg.Collect(s.now); got.NavBlocked != tt.blocked {
				t.Errorf("nav_blocked_total %d, want %d", got.NavBlocked, tt.blocked)
			}
		})
	}
}
