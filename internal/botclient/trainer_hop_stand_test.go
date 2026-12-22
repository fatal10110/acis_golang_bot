package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestTrainerHopStand checks the visit's stand point of a trainer in sight
// away on a hop (hopStand, #1408): the bot at the landing leaves the visit's
// own stand point (a line stand point the walker routes to) alone, and takes
// the ground the planner routes to beside the trainer when the walker finds
// no route to that line stand point, which the abstract graph does not rule
// out (the Rune guild halls, #1411).
func TestTrainerHopStand(t *testing.T) {
	tests := []struct {
		name string
		// noRoute is the planner's answer for the line stand point: it
		// finds no route to it, kept as hopRoute keeps the answers.
		noRoute bool
		away    bool
		want    bool
	}{
		{"the line stand point routes", false, true, false},
		{"the line stand point does not route", true, true, true},
		{"not away on a hop", true, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := awayBrain(t)
			now := at(10 * time.Second)
			b.world.Apply(NPCInfo{ObjectID: trainerObj, NPCID: TrainerNPC, Pos: TrainerHopSpawn}, now)
			from, to := TrainerHopLanding, TrainerHopSpawn
			b.world.Self.move = StopAt(from)
			if !tt.away {
				b.train.hop.phase = hopNone
			}
			sp, ok := b.walker().standPoint(from, to, visitTalkRange, nav.StandLine, 0)
			if !ok || within3(from, to, talkReach) {
				t.Fatalf("the fixture has no line stand point (%v %v) or the bot is within reach already", sp, ok)
			}
			if tt.noRoute {
				b.train.hop.walks = map[hopPair]hopRoute{{from: from, to: sp}: {sp, false}}
			}
			v := &b.train.v
			v.obj = trainerObj
			b.hopStand(v, now)
			if got := v.stand != (Point{}); got != tt.want {
				t.Fatalf("stand %v, want a stand point given: %v", v.stand, tt.want)
			}
			if tt.want && (!within3(v.stand, to, talkReach) || !v.noLine || !b.walker().routes(from, v.stand)) {
				t.Errorf("stand %v noLine %v, want ground within %d of the trainer that the walker routes to, noLine set", v.stand, v.noLine, talkReach)
			}
		})
	}
}
