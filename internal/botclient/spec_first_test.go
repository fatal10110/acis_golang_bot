package botclient_test

// The worked example of docs/agents/test-strategy.md, "The brain spec suite":
// a session's entry and its first decision.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

const (
	firstWolf int32 = 0x20000001
	// firstSoon bounds a decision: the reaction delay and the tick are both
	// under it. A spec bounds when, and never asserts the instant.
	firstSoon = 5 * time.Second
)

// Features: kernel, rest.
//
// TestSpecFirstDecision: the burst makes the world and the first decision is
// taken on it. A support bot with no leader leaves a monster in sight alone,
// and one that enters hurt sits down to rest.
func TestSpecFirstDecision(t *testing.T) {
	for _, tt := range []struct {
		name string
		hp   int32
		// rule wrote want, the first frame; "" sends nothing.
		rule string
		want botwire.ClientPacket
	}{
		{"hurt, it rests", 10, "rest", sitToggle},
		{"healthy, it sends nothing", 100, "", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// What a spec configures, it passes here. specConfig turns off
			// the idle drift, a choice of the brain's random source.
			s := newSpec(t, specConfig())
			// The history is events: what the login told.
			s.enter(me(0, 20, 0), vitals(tt.hp, 100), monster(firstWolf, 20001, botclient.Point{X: 40}))
			if tt.rule != "" {
				s.want(firstSoon, tt.rule, tt.want)
				return
			}
			sent, err := s.d.PlayUntil(s.now.Add(time.Minute))
			if err != nil || len(s.sent)+len(sent) != 0 {
				t.Fatalf("sent %v then %v, %v, want no frame", s.sent, sent, err)
			}
		})
	}
}

// Features: kernel, pvp.
//
// TestSpecFirstDecisionToFightBack: a later decision is taken on what the
// server answered. Selecting and attacking are the same Action frame, so the
// spec tells them apart by the history: the second follows the server's
// confirmation of the target.
func TestSpecFirstDecisionToFightBack(t *testing.T) {
	s := newSpec(t, specConfig())
	s.enter(me(0, 20, 0), monster(firstWolf, 20001, botclient.Point{X: 40}))
	s.feed(botclient.AutoAttackStart{ObjectID: selfID},
		botclient.Attack{AttackerID: firstWolf, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}},
		vitals(90, 100))
	click := botwire.ClientAction{ObjectID: firstWolf}
	s.want(firstSoon, "attacked", click) // selects it
	s.feed(botclient.MyTargetSelected{ObjectID: firstWolf})
	s.want(firstSoon, "attacked", click) // attacks it
}
