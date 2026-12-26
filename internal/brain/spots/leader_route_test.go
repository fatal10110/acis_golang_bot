package spots

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestLeaderDeathOnTheWayTeachesTheNearPacks holds the rule of #1590: a party leader that died on
// the way to its spot (it never arrived) reads every aggressive spot of that route within
// routeReadBelow levels as risky for DeathAvoid, whatever monster killed it. The leaders of run
// 59b103b died to a monster of another spot on the way back from a restart (a different monster
// of the same corridor than the one before) and the lesson of #1578 reads only the spots that
// spawn the one that killed it (spawnsNPC): 14 of the 23 deaths after a restart followed a death
// on the way. A solo bot keeps the narrow lesson (TestRouteLearnsFromADeathOnTheWay).
func TestLeaderDeathOnTheWayTeachesTheNearPacks(t *testing.T) {
	const other int32 = 888 // spawned by no spot: a monster of another spot, or one that roams
	for _, tt := range []struct {
		name    string
		leader  bool
		mate    int32
		npc     int32
		aggro   int
		arrived bool
		refuse  bool
	}{
		{"a leader, another monster killed it", true, 20, other, 20, false, true},
		{"a leader, the pack's own monster killed it", true, 20, packNPC, 20, false, true},
		{"a solo bot keeps the narrow lesson", false, 0, other, 20, false, false},
		{"a lower member lowers the reading", true, 12, other, 4, false, true},
		{"a leader, a pack under the reading", true, 20, other, 4, false, false},
		{"a leader, a death at the spot", true, 20, other, 20, true, false},
		{"a leader, a death by a player", true, 20, 0, 20, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sibling := farmSpot("sibling", 4600, 18, 22)
			rig := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 2, tt.aggro, z) }, sibling)
			s := rig.s
			if tt.leader {
				asLeader(s, tt.mate)
			}
			s.pickSpot(at(0))
			if f := s.Farm(); !f.Held || f.Spot != 0 {
				t.Fatalf("farms %+v, want the near spot first\n%s", f, rig.buf)
			}
			s.visit.arrived = tt.arrived
			s.NoteDeath(tt.npc, at(time.Second))
			s.Died(at(time.Second))
			rig.buf.Reset()
			s.pickSpot(at(time.Minute))
			f := s.Farm()
			if refused := rig.count("answer=refused"); (refused > 0) != tt.refuse {
				t.Errorf("%d refusals, want refused %v:\n%s", refused, tt.refuse, rig.buf)
			}
			if !f.Held || tt.refuse && f.Spot != 1 || !tt.refuse && f.Spot == 1 {
				t.Errorf("farms %+v, want %v\n%s", f, map[bool]string{true: "the far spot", false: "a spot of the pack's walk"}[tt.refuse], rig.buf)
			}
		})
	}
}
