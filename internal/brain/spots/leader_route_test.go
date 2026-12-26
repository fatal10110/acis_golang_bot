package spots

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestLeaderDeathOnTheWayTeachesTheNearPacks holds the rule of #1590: a bot that died on the way
// to its spot (it never arrived) notes the aggressive spots of that route (learnRoute, whatever
// monster killed it), and reads them risky for DeathAvoid while it leads bot members and their
// monsters are within routeReadBelow levels under its party's lowest. The leaders of run 59b103b
// died to a monster of another spot on the way back from a restart (a different monster of the
// same corridor than the one before) and the lesson of #1578 reads only the spots that spawn the
// one that killed it (spawnsNPC). Of the 23 deaths after a restart, 14 followed a death on the
// way that taught a lesson, and in 11 of them the bot led no party yet: the lesson is read, not
// taught, by the leader. A solo bot keeps the narrow lesson (TestRouteLearnsFromADeathOnTheWay).
// A spot the route starts or ends within the reach of (routeHit.end) is no lesson: no route
// avoids it.
func TestLeaderDeathOnTheWayTeachesTheNearPacks(t *testing.T) {
	const other int32 = 888 // spawned by no spot: a monster of another spot, or one that roams
	const (
		far     = 1 // the spot a refused walk leaves the bot
		sibling = 3 // the spot beside the near one, which a walk that is not refused takes
	)
	for _, tt := range []struct {
		name string
		// leadDied, leadPicks: the bot leads a bot party of a member of level mate at the death,
		// at the next pick.
		leadDied, leadPicks bool
		mate                int32
		npc                 int32
		aggro               int
		arrived             bool
		// pack is the pack's centre (zero: 2750, 2000, on the walk); from is where the bot picks
		// again (zero: where it died, at the start).
		pack, from Point
		want       int
		refuse     bool
	}{
		{name: "a leader, another monster killed it", leadDied: true, leadPicks: true, mate: 20, npc: other, aggro: 20, want: far, refuse: true},
		{name: "a leader, the pack's own monster killed it", leadDied: true, leadPicks: true, mate: 20, npc: packNPC, aggro: 20, want: far, refuse: true},
		{name: "a solo bot keeps the narrow lesson", mate: 20, npc: other, aggro: 20, want: sibling},
		{name: "solo at the death, a leader at the pick", leadPicks: true, mate: 20, npc: other, aggro: 20, want: far, refuse: true},
		{name: "a leader at the death, solo at the pick", leadDied: true, mate: 20, npc: other, aggro: 20, want: sibling},
		{name: "a lower member lowers the reading", leadDied: true, leadPicks: true, mate: 12, npc: other, aggro: 4, want: far, refuse: true},
		{name: "a pack under the reading", leadDied: true, leadPicks: true, mate: 20, npc: other, aggro: 4, want: sibling},
		{name: "a death at the spot", leadDied: true, leadPicks: true, mate: 20, npc: other, aggro: 20, arrived: true, want: sibling},
		{name: "a death by a player", leadDied: true, leadPicks: true, mate: 20, aggro: 20, want: sibling},
		{
			name: "a pick from inside the pack's reach", leadDied: true, leadPicks: true, mate: 20, npc: other, aggro: 20,
			from: Point{X: 2000, Y: 2000}, want: sibling,
		},
		{
			name: "a pack beside the destination", leadDied: true, leadPicks: true, mate: 20, npc: other, aggro: 20,
			pack: Point{X: 4500, Y: 2500}, want: sibling,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := tt.pack
			if p == (Point{}) {
				p = Point{X: 2750, Y: 2000}
			}
			rig := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", p.X, p.Y, 2, tt.aggro, z) },
				farmSpot("sibling", 4600, 18, 22))
			s := rig.s
			if tt.leadDied {
				asLeader(s, tt.mate)
			}
			s.pickSpot(at(0))
			if f := s.Farm(); !f.Held || f.Spot != 0 {
				t.Fatalf("farms %+v, want the near spot first\n%s", f, rig.buf)
			}
			s.visit.arrived = tt.arrived
			s.NoteDeath(tt.npc, at(time.Second))
			s.Died(at(time.Second))
			if tt.leadPicks && !tt.leadDied {
				asLeader(s, tt.mate)
			}
			if !tt.leadPicks && tt.leadDied {
				s.slotOf = func() botclient.Command { return botclient.Command{} }
			}
			if tt.from != (Point{}) {
				s.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: tt.from}, at(time.Second))
			}
			rig.buf.Reset()
			s.pickSpot(at(time.Minute))
			f := s.Farm()
			if refused := rig.count("answer=refused"); (refused > 0) != tt.refuse {
				t.Errorf("%d refusals, want refused %v:\n%s", refused, tt.refuse, rig.buf)
			}
			if !f.Held || f.Spot != tt.want {
				t.Errorf("farms %+v, want spot %d\n%s", f, tt.want, rig.buf)
			}
		})
	}
}
