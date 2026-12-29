package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// A leader on another floor (#1672): a deck over open ground, with or without a
// ramp up its east side. The deck covers x 1280..1776, y 1600..2416.

const deckZ = 256

// deckTerrain is a deck at height over the ground, its ramp climbing 16 a cell
// from the east.
func deckTerrain(height int16, ramp bool) *geotest.Terrain {
	t := (&geotest.Terrain{}).AddDeck(80, 100, 110, 150, height)
	for i := range int(height)/16 - 1 {
		if ramp {
			t.Raise(111+i, 118, 111+i, 132, height-int16(16*(i+1)))
		}
	}
	return t
}

// The places of these tests: the leader under and on the deck at one spot of the
// map, and near the deck's west edge.
var (
	under = Point{X: 1520, Y: 2000}
	onTop = Point{X: 1520, Y: 2000, Z: deckZ}
	edge  = Point{X: 1304, Y: 2000, Z: deckZ}
)

// deckFrig is a member at home, west of the deck, whose leader stands at lead.
func deckFrig(t *testing.T, terrain *geotest.Terrain, lead Point) *frig {
	t.Helper()
	n, err := buildTestNav(terrain, navWindow(0, 0, 3, 1))
	if err != nil {
		t.Fatal(err)
	}
	f := newFrig(t, frigOpts{nav: true})
	f.useNav(n)
	f.join(lead)
	return f
}

// standsAt is the leader in sight standing at p, facing east.
func (f *frig) standsAt(p Point, now time.Duration) {
	f.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: p, Running: true, RunSpeed: 170, WalkSpeed: 50}, at(now))
}

// floorRun is the closed loop of rule "follow" over these tests' geodata: the
// server answers each move at once.
type floorRun struct {
	f     *frig
	now   time.Duration
	moves int
}

// run plays d of decisions, a tenth of a second apart.
func (r *floorRun) run(t *testing.T, d time.Duration) {
	t.Helper()
	f := r.f
	for end := r.now + d; r.now < end; r.now += 100 * time.Millisecond {
		now := at(r.now)
		f.p.FollowSpend(now)
		f.wk.SpendWake(now)
		a, _ := f.p.Follow(now)
		to, ok := moveTo(t, a)
		if !ok {
			continue
		}
		r.moves++
		f.wk.Sent(a, now)
		to.Z += 23
		answer := botclient.MoveToLocation{ObjectID: selfID, Origin: f.w.Self.Position(now), Dest: to}
		f.wk.Observe(answer, now)
		f.w.Apply(answer, now)
	}
}

func (r *floorRun) plans() (sum uint64) {
	for _, v := range r.f.reg.Collect(t0).NavPlans {
		sum += v
	}
	return sum
}

// atSlotOn fails unless the member stands by the leader at lead on floor z.
func (r *floorRun) atSlotOn(t *testing.T, lead Point, z int32) {
	t.Helper()
	me := r.f.wk.Standing(at(r.now))
	if me.Z != z || dist(me, lead) > float64(r.f.cfg.Persona.Follow.MaxDist) || r.f.p.follow.slot.traveling {
		t.Fatalf("member at %v (traveling %v, stuck %v), want it by the leader at %v on floor %d",
			me, r.f.p.follow.slot.traveling, r.f.p.follow.slot.stuck, lead, z)
	}
}

// still fails unless a minute with the leader where it is sends and plans
// nothing.
func (r *floorRun) still(t *testing.T) {
	t.Helper()
	moves, plans := r.moves, r.plans()
	r.run(t, time.Minute)
	if r.moves != moves || r.plans() != plans {
		t.Errorf("%d moves and %d plans with the leader still, want none", r.moves-moves, r.plans()-plans)
	}
}

// TestFollowClimbsToALeaderOverIt: a leader that goes from under a deck onto it,
// or back, without moving on the map is followed to its floor, in sight and by
// its PartyMemberPosition alike.
func TestFollowClimbsToALeaderOverIt(t *testing.T) {
	for _, tc := range []struct {
		name  string
		sight bool
	}{{"in sight", true}, {"reported", false}} {
		t.Run(tc.name, func(t *testing.T) {
			f := deckFrig(t, deckTerrain(deckZ, true), under)
			if !tc.sight {
				f.w.Apply(botclient.DeleteObject{ObjectID: leaderID}, t0)
			}
			r := &floorRun{f: f}
			lead := func(p Point) {
				if tc.sight {
					f.standsAt(p, r.now)
				} else {
					f.reportAt(p, at(r.now))
				}
			}
			for _, p := range []Point{under, onTop, under} {
				lead(p)
				r.run(t, 30*time.Second)
				r.atSlotOn(t, p, p.Z)
			}
			r.still(t)
		})
	}
}

// TestFollowComesDownFromADeck: a leader that goes from a deck onto the ground
// right beside it, a cell with one layer, is followed down.
func TestFollowComesDownFromADeck(t *testing.T) {
	for _, tc := range []struct {
		name  string
		sight bool
	}{{"in sight", true}, {"reported", false}} {
		t.Run(tc.name, func(t *testing.T) {
			f := deckFrig(t, deckTerrain(deckZ, true), edge)
			if !tc.sight {
				f.w.Apply(botclient.DeleteObject{ObjectID: leaderID}, t0)
			}
			r := &floorRun{f: f}
			lead := func(p Point) {
				if tc.sight {
					f.standsAt(p, r.now)
				} else {
					f.reportAt(p, at(r.now))
				}
			}
			beside := Point{X: 1240, Y: 2000}
			for _, p := range []Point{edge, beside} {
				lead(p)
				r.run(t, 30*time.Second)
				r.atSlotOn(t, p, p.Z)
			}
			r.still(t)
		})
	}
}

// TestFollowSettlesOnARampByADeck: the floor of a member at its slot is judged
// against the slot from where it stands, as its arrival is, so the slot is not
// taken again and again, and rule "pull" counts it as there. The leader is under
// the deck, the member by the ramp east of it.
func TestFollowSettlesOnARampByADeck(t *testing.T) {
	rampLead := Point{X: 1718, Y: 2122}
	onRamp := Point{X: 1911, Y: 2122, Z: 112}
	for _, tc := range []struct{ mine, slot Point }{
		// On the ramp, far over the leader, and at the slot on the map.
		{Point{X: 1870, Y: 2110, Z: 160}, onRamp},
		// The server's height at the end of a move is over the floor: 135
		// reads as the deck where the member stands at 112, by the ground.
		{Point{X: 1911, Y: 2122, Z: 135}, Point{X: 1770, Y: 2122}},
	} {
		mine := tc.mine
		f := deckFrig(t, deckTerrain(deckZ, true), rampLead)
		f.w.Apply(botclient.DeleteObject{ObjectID: leaderID}, t0)
		f.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: rampLead, Heading: headingUnits / 2, Running: true, RunSpeed: 170, WalkSpeed: 50}, t0)
		f.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: mine, Fast: true}, t0)
		slot := &f.p.follow.slot
		slot.leader, slot.anchored, slot.anchor, slot.dest = leaderID, true, rampLead, tc.slot
		r := &floorRun{f: f}
		r.still(t)
		if _, armed := f.p.FollowDue(); armed {
			t.Errorf("member at %v: a re-path pending for its floor", mine)
		}
		if !f.p.atSlot(rampLead, at(r.now)) {
			t.Errorf("member at %v: not at its slot %v", mine, tc.slot)
		}
	}
}

// TestFollowComesDownFromStairs: the leader's floor is judged against the slot,
// not against where the leader stood when it was taken. A leader that stops on
// the one-layer ramp, then walks down and stops beside it within Repath, is
// followed down from a slot on the deck.
func TestFollowComesDownFromStairs(t *testing.T) {
	onRamp := Point{X: 1827, Y: 1954, Z: 192}
	mine := Point{X: 1677, Y: 1959, Z: deckZ}
	beside := Point{X: 1848, Y: 1807}
	f := deckFrig(t, deckTerrain(deckZ, true), onRamp)
	f.w.Apply(botclient.DeleteObject{ObjectID: leaderID}, t0)
	f.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: mine, Fast: true}, t0)
	slot := &f.p.follow.slot
	slot.leader, slot.anchored, slot.anchor, slot.dest = leaderID, true, onRamp, mine
	r := &floorRun{f: f}
	f.reportAt(onRamp, at(r.now))
	r.still(t)
	f.reportAt(beside, at(r.now))
	r.run(t, 30*time.Second)
	r.atSlotOn(t, beside, beside.Z)
	r.still(t)
}

// TestFollowWalksBackToItsLeadersFloor: a member that ends up under its leader
// with the leader where it was, after a fight, goes back up to it.
func TestFollowWalksBackToItsLeadersFloor(t *testing.T) {
	f := deckFrig(t, deckTerrain(deckZ, true), onTop)
	f.standsAt(onTop, 0)
	r := &floorRun{f: f}
	r.run(t, 30*time.Second)
	r.atSlotOn(t, onTop, deckZ)
	me := f.w.Self.Position(at(r.now))
	me.X, me.Z = me.X+16, 0
	down := botclient.TeleportToLocation{ObjectID: selfID, Pos: me, Fast: true}
	f.wk.Observe(down, at(r.now))
	f.w.Apply(down, at(r.now))
	r.run(t, 30*time.Second)
	r.atSlotOn(t, onTop, deckZ)
}

// TestFollowSlotStaysOnItsLeadersFloor: a slot drawn off a deck's edge is not
// taken on the ground under it, though stairs join the two.
func TestFollowSlotStaysOnItsLeadersFloor(t *testing.T) {
	f := deckFrig(t, deckTerrain(deckZ, true), edge)
	f.standsAt(edge, 0)
	r := &floorRun{f: f}
	r.run(t, 30*time.Second)
	if got := f.p.follow.slot.dest.Z; got != deckZ {
		t.Errorf("slot %v, want one on the leader's floor at %d", f.p.follow.slot.dest, deckZ)
	}
	r.atSlotOn(t, edge, deckZ)
	r.still(t)
}

// TestFollowWaitsForALeaderItCannotReach: a leader up where no way leads ends
// the walk, with no plan repeated, and is followed again once it comes down.
func TestFollowWaitsForALeaderItCannotReach(t *testing.T) {
	for _, tc := range []struct {
		name string
		up   Point
	}{{"over the member", onTop}, {"at the deck's edge", edge}} {
		t.Run(tc.name, func(t *testing.T) {
			f := deckFrig(t, deckTerrain(deckZ, false), under)
			f.standsAt(under, 0)
			r := &floorRun{f: f}
			r.run(t, 30*time.Second)
			r.atSlotOn(t, under, 0)
			plans := r.plans()
			f.standsAt(tc.up, r.now)
			r.run(t, 30*time.Second)
			if !f.p.follow.slot.stuck || r.plans()-plans > 2 {
				t.Errorf("stuck %v after %d plans, want stuck after at most 2", f.p.follow.slot.stuck, r.plans()-plans)
			}
			r.still(t)
			// Down again where it was on the map, then on.
			f.standsAt(under, r.now)
			r.run(t, 30*time.Second)
			r.atSlotOn(t, under, 0)
			down := Point{X: 2400, Y: 2000}
			f.standsAt(down, r.now)
			r.run(t, 30*time.Second)
			r.atSlotOn(t, down, 0)
		})
	}
}

// TestFollowReadsNoFloorFromAMovingLeader: the height of a leader on the move
// lies between those of its move's ends, so its floor is read once it stands.
func TestFollowReadsNoFloorFromAMovingLeader(t *testing.T) {
	f := deckFrig(t, deckTerrain(deckZ, true), under)
	f.standsAt(under, 0)
	r := &floorRun{f: f}
	r.run(t, 30*time.Second)
	// 100 units and a whole floor, at 170 a second: three quarters of the way
	// its height is the deck's.
	to := Point{X: under.X + 100, Y: under.Y, Z: deckZ}
	f.w.Apply(botclient.MoveToLocation{ObjectID: leaderID, Origin: under, Dest: to}, at(r.now))
	f.follows(r.now + 450*time.Millisecond)
	if _, armed := f.p.FollowDue(); armed {
		t.Fatal("a re-path for the floor of a leader on the move")
	}
	f.follows(r.now + time.Second)
	if _, armed := f.p.FollowDue(); !armed {
		t.Error("no re-path once the leader stands on the deck")
	}
}

// TestFollowPlansNoMoreOnAHill: a slope is one floor however much the leader
// climbs within Repath of where it stood.
func TestFollowPlansNoMoreOnAHill(t *testing.T) {
	// simHills rises 16 a cell from x 1024.
	low, high := Point{X: 1096, Y: 2000, Z: 64}, Point{X: 1304, Y: 2000, Z: 272}
	f := deckFrig(t, simHills(), low)
	f.standsAt(low, 0)
	r := &floorRun{f: f}
	r.run(t, 30*time.Second)
	f.standsAt(high, r.now)
	r.still(t)
}

// TestFollowKeepsAFarSlotOverALowDeck: a member with a long way still to its
// slot walks on for a leader that changed to a floor less than followFloor up, as
// before (#1613), and takes a new slot for one higher, without waiting to arrive.
func TestFollowKeepsAFarSlotOverALowDeck(t *testing.T) {
	lead := Point{X: 8008, Y: 2000}
	for _, tc := range []struct {
		name  string
		deck  int16
		taken bool
	}{{"a low deck", 96, false}, {"a storey up", deckZ, true}} {
		t.Run(tc.name, func(t *testing.T) {
			terrain := (&geotest.Terrain{}).AddDeck(490, 100, 520, 150, tc.deck)
			n, err := buildTestNav(terrain, navWindow(0, 0, 3, 1))
			if err != nil {
				t.Fatal(err)
			}
			f := newFrig(t, frigOpts{nav: true})
			f.useNav(n)
			f.join(lead)
			f.w.Apply(botclient.DeleteObject{ObjectID: leaderID}, t0)
			f.reportAt(lead, t0)
			f.follows(0, f.cfg.Persona.Follow.DelayMin)
			f.p.FollowSpend(at(f.cfg.Persona.Follow.DelayMin))
			up := Point{X: lead.X, Y: lead.Y, Z: int32(tc.deck)}
			if taken, slot := slotAfter(f, time.Second, up); taken != tc.taken {
				t.Errorf("new slot %v %v, want %v", taken, slot, tc.taken)
			}
		})
	}
}

// TestPullWaitsForTheSlotOnTheLeadersFloor: rule "pull" runs above "follow", so
// it holds while the slot is on another floor than the leader, or the member
// stands off the slot's, and follow moves it.
func TestPullWaitsForTheSlotOnTheLeadersFloor(t *testing.T) {
	for _, tc := range []struct {
		name         string
		slotZ, mineZ int32
		pull         bool
	}{
		{"all on the deck", deckZ, deckZ, true},
		{"the slot under it", 0, 0, false},
		{"the member under it", deckZ, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, _ := pullRig(t)
			n, err := buildTestNav(deckTerrain(deckZ, true), navWindow(0, 0, 3, 1))
			if err != nil {
				t.Fatal(err)
			}
			f.useNav(n)
			f.standsAt(onTop, 0)
			f.w.Apply(botclient.NPCInfo{ObjectID: mobID, NPCID: mobNPC, Attackable: true, Pos: Point{X: onTop.X + 150, Y: onTop.Y, Z: deckZ}}, t0)
			f.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: onTop.X - 200, Y: onTop.Y, Z: tc.mineZ}, Fast: true}, t0)
			f.p.follow.slot.anchor = onTop
			f.p.follow.slot.dest = Point{X: onTop.X - 200, Y: onTop.Y, Z: tc.slotZ}
			if _, ok := f.p.Pull(at(time.Second)); ok != tc.pull {
				t.Errorf("pull %v, want %v", ok, tc.pull)
			}
		})
	}
}
