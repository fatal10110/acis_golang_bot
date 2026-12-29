package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// The slot a member keeps while it has a long way to it (#1613): what keeps it,
// and what takes a new one.

// farLead is where the leader of these tests stands first, out of sight far
// east of home.
var farLead = Point{X: home.X + 8000, Y: home.Y}

// reportAt is the leader's PartyMemberPosition at p.
func (f *frig) reportAt(p Point, now time.Time) {
	f.w.Apply(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: p}}}, now)
}

// farWalk is a member walking to its slot behind a leader at farLead, out of
// its sight.
func farWalk(t *testing.T, f *frig) {
	t.Helper()
	f.join(farLead)
	f.w.Apply(botclient.DeleteObject{ObjectID: leaderID}, t0)
	f.reportAt(farLead, t0)
	f.follows(0)
	a, _ := f.follows(f.cfg.Persona.Follow.DelayMin)
	f.p.FollowSpend(at(f.cfg.Persona.Follow.DelayMin))
	if _, moved := moveTo(t, a); !moved || !f.p.follow.slot.traveling {
		t.Fatalf("no walk to the first slot: %v", a.Kind())
	}
}

// slotAfter reports the leader at each place in turn, a second apart from
// after on, and returns whether the member planned a new slot, and the one it
// walks to then.
func slotAfter(f *frig, after time.Duration, places ...Point) (taken bool, slot Point) {
	now := after
	for _, p := range places {
		f.reportAt(p, at(now))
		f.follows(now)
		if _, armed := f.p.FollowDue(); armed {
			old := f.p.follow.slot.anchor
			f.follows(now + f.cfg.Persona.Follow.DelayMin)
			return f.p.follow.slot.anchor != old, f.p.follow.slot.dest
		}
		now += time.Second
	}
	return false, f.p.follow.slot.dest
}

// TestFollowKeepsAFarSlot: the slot is kept while the leader's shift from where
// it was taken is small against the way still to go, and taken again once the
// shift is past the cap, past its share of the way, or up a floor. Shifts are
// measured from where the slot was taken, so small steps add up.
func TestFollowKeepsAFarSlot(t *testing.T) {
	east := func(d int32) Point { return Point{X: farLead.X + d, Y: farLead.Y} }
	for _, tc := range []struct {
		name   string
		places []Point
		// at is where the member stands when the reports come, zero for home.
		at Point
		// after is when the first report comes, zero for a second in.
		after time.Duration
		// refused is set when the walk to the slot ended unreachable.
		refused bool
		taken   bool
	}{
		{name: "a leader 400 on", places: []Point{east(400)}},
		{name: "a leader 900 on", places: []Point{east(900)}},
		{name: "a leader 400 on and a floor's height up a slope", places: []Point{{X: farLead.X + 400, Y: farLead.Y, Z: followFloor}}},
		{name: "a leader that teleported past the cap", places: []Point{east(1100)}, taken: true},
		{name: "a leader in two steps past the cap", places: []Point{east(600), east(1100)}, taken: true},
		{name: "a leader 600 on, the member 2000 short of its slot", places: []Point{east(600)}, at: Point{X: farLead.X - 2000, Y: farLead.Y}, taken: true},
		{name: "a leader 400 on and on another floor", places: []Point{{X: farLead.X + 400, Y: farLead.Y, Z: followFloor + 64}}, taken: true},
		{name: "a leader 400 on and a floor down", places: []Point{{X: farLead.X + 400, Y: farLead.Y, Z: -followFloor - 64}}, taken: true},
		{name: "a leader 400 on, the walk to the slot refused", places: []Point{east(400)}, refused: true, taken: true},
		{name: "a leader 400 on, the slot held too long", places: []Point{east(400)}, after: followHoldFor + time.Second, taken: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFrig(t, frigOpts{nav: true})
			farWalk(t, f)
			old := f.p.follow.slot.dest
			if tc.refused {
				f.p.follow.slot.traveling, f.p.follow.slot.stuck = false, true
			}
			if tc.at != (Point{}) {
				f.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: tc.at, Fast: true}, t0)
			}
			taken, slot := slotAfter(f, max(tc.after, time.Second), tc.places...)
			if taken != tc.taken {
				t.Fatalf("new slot = %v, want %v", taken, tc.taken)
			}
			lead := tc.places[len(tc.places)-1]
			if !taken {
				if slot != old || f.wk.Dest() != old {
					t.Errorf("walks to %v, slot %v, want the slot %v kept", f.wk.Dest(), slot, old)
				}
				return
			}
			if d := dist(slot, lead); d > float64(f.cfg.Persona.Follow.MaxDist)+60 {
				t.Errorf("new slot %v is %.0f from the leader at %v", slot, d, lead)
			}
		})
	}
}

// TestFollowTakesASlotOnTheLeadersNewFloor: a leader that climbed onto higher
// ground little farther on is followed up there at once, however far the
// member still has to go.
func TestFollowTakesASlotOnTheLeadersNewFloor(t *testing.T) {
	const top = 320
	// A ramp east of the leader's first spot, up to a plateau.
	terrain := &geotest.Terrain{}
	ramp := int((farLead.X + 100) / 16)
	for i := range top / 16 {
		terrain.Raise(ramp+i, 0, ramp+i, 400, int16(16*(i+1)))
	}
	terrain.Raise(ramp+top/16, 0, ramp+top/16+100, 400, top)
	n, err := buildTestNav(terrain, navWindow(0, 0, 3, 1))
	if err != nil {
		t.Fatal(err)
	}
	f := newFrig(t, frigOpts{nav: true})
	f.useNav(n)
	farWalk(t, f)
	up := Point{X: farLead.X + 800, Y: farLead.Y, Z: top}
	taken, slot := slotAfter(f, time.Second, up)
	if !taken || slot.Z != top {
		t.Fatalf("new slot = %v %v, want one on the leader's floor at %d", taken, slot, top)
	}
}
