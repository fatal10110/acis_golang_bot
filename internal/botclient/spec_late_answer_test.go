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
// The bot's process stalls with a walk segment unanswered (#1274): the wake
// that runs before the answer is read gives the segment up and clicks toward
// where the leader is by now. The server answers clicks in the order it takes
// them, so the first answer is still the given-up segment's: it is no desync,
// and the second segment waits for its own answer, which is one when it
// heads elsewhere.
func TestSpecLateAnswerOfAGivenUpSegment(t *testing.T) {
	// elsewhere is a destination neither click asked for.
	elsewhere := botclient.Point{X: 40, Y: 300}
	tests := []struct {
		name string
		// answers are the destinations the server's moves of the bot head
		// for after both clicks, in order.
		answers func(first, second botclient.Point) []botclient.Point
		desyncs uint64
	}{
		{
			name:    "the given-up segment's answer, then the second's own",
			answers: func(first, second botclient.Point) []botclient.Point { return []botclient.Point{first, second} },
		},
		{
			name:    "the given-up segment's answer, then another destination for the second",
			answers: func(first, _ botclient.Point) []botclient.Point { return []botclient.Point{first, elsewhere} },
			desyncs: 1,
		},
		{
			name:    "no late answer: another destination for the second",
			answers: func(_, _ botclient.Point) []botclient.Point { return []botclient.Point{elsewhere} },
			desyncs: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reg := botmetrics.NewRegistry()
			s, first, second := givenUpSegment(t, reg)
			for _, to := range tt.answers(first.To, second.To) {
				s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: first.Origin, Dest: to})
			}
			if got := reg.Collect(s.now).NavDesync; got != tt.desyncs {
				t.Errorf("nav_desync_total %d, want %d", got, tt.desyncs)
			}
		})
	}
}

// givenUpSegment is a party member counting in reg whose first
// click toward its leader went unanswered past the segment's answer wait: the
// wake that runs before the answer is read gives it up and clicks the second,
// toward where the leader is by now. It returns the spec and the two clicks.
func givenUpSegment(t *testing.T, reg *botmetrics.Registry) (s *spec, first, second botwire.ClientMoveBackwardToLocation) {
	t.Helper()
	cfg := specConfig()
	cfg.Nav, cfg.Metrics = botclient.FixtureNav(t), reg.NewBot()
	s = newSpec(t, cfg)
	// inPartyBehindLeader, spelled out: it takes no configuration, and
	// this spec counts on cfg.Metrics.
	s.enter(me(0, 20, 0), leader)
	s.feed(botclient.AskJoinParty{Requester: leaderName})
	s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	s.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}})
	s.feed(botclient.MoveToLocation{ObjectID: leaderID, Origin: leader.Pos, Dest: botclient.Point{X: 1500}})
	first = s.until(10*time.Second, botwire.ClientMoveBackwardToLocation{}).(botwire.ClientMoveBackwardToLocation)

	// The leader walks on, and the bot notices while its click is
	// unanswered: the status of its own wakes a decision, which arms
	// the re-path (without one the second click heads for the old
	// slot). Then nothing is read for longer than a segment's
	// answer wait: the answer is still in the socket, the reader
	// has queued nothing, so the timer's wake has nothing to read
	// first (an answer already queued is applied before the wake).
	s.feed(botclient.MoveToLocation{ObjectID: leaderID, Origin: botclient.Point{X: 900}, Dest: botclient.Point{X: 1500}}, vitals(100, 100))
	if frames := s.framesFor(time.Second); len(frames) != 0 {
		t.Fatalf("frames %#v while the first segment waits for its answer", frames)
	}
	s.now = s.now.Add(10 * time.Second)
	if _, err := s.d.OffSchedule().Wake(s.now); err != nil {
		t.Fatalf("wake: %v", err)
	}
	s.sent = append(s.sent, s.d.Sent()...)
	second = s.until(10*time.Second, botwire.ClientMoveBackwardToLocation{}).(botwire.ClientMoveBackwardToLocation)

	if d := second.To.X - first.To.X; d < 100 {
		t.Fatalf("second segment to %+v ends %d past the first to %+v, want it to follow the leader on", second.To, d, first.To)
	}
	return s, first, second
}
