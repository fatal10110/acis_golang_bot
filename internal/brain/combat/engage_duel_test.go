package combat

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// duelRig is a duel on the synthetic nav: the bot inside the U, its foe
// behind the base (the straight line closed), and moveOK the test's own: it
// counts the calls the engagement makes to it.
type duelRig struct {
	*rig
	allow func(to Point) bool
	calls int
}

func newDuelRig(t *testing.T) *duelRig {
	t.Helper()
	d := &duelRig{allow: func(Point) bool { return true }}
	hooks := Hooks{
		Duel: func() facts.Duel { return facts.Duel{Active: true, Foe: mobID} },
		MoveOK: func(_, to Point, _ time.Time) bool {
			d.calls++
			return d.allow(to)
		},
	}
	d.rig = newRig(t, testNav(t), scenePoint(geotest.UInside, 0, 0), nil, travelMap(), hooks)
	d.mob(mobID, scenePoint(geotest.UBehind, 0, 0))
	d.w.Target = mobID
	return d
}

// TestEngageWalkDuelHold: in a duel with no stand point passing moveOK the bot
// holds where it stands (no walk, no attack), searches again only after
// duelStandRetry or once the foe moved walk.SameDest, and walks once a point
// passes.
func TestEngageWalkDuelHold(t *testing.T) {
	reach := Reach{}
	now := at(time.Second)
	t.Run("no point holds, the retry is timed", func(t *testing.T) {
		d := newDuelRig(t)
		d.allow = func(Point) bool { return false }
		a, held := d.c.EngageWalk(mobID, reach, now)
		if !held || a.Kind() != botclient.ActHold || d.c.EngageStand() != (Point{}) || d.c.EngageTarget() != mobID {
			t.Fatalf("no point: held %v kind %v stand %+v target %d, want a hold on the foe with no stand", held, a.Kind(), d.c.EngageStand(), d.c.EngageTarget())
		}
		if d.c.Blacklisted(mobID, now) {
			t.Error("a duel foe with no stand point is blacklisted")
		}
		d.allow = func(Point) bool { return true }
		before := d.calls
		a, held = d.c.EngageWalk(mobID, reach, now.Add(duelStandRetry-time.Millisecond))
		if !held || a.Kind() != botclient.ActHold || d.calls != before || d.c.EngageStand() != (Point{}) {
			t.Errorf("inside duelStandRetry: held %v kind %v, %d new moveOK calls, stand %+v, want the hold with no new search", held, a.Kind(), d.calls-before, d.c.EngageStand())
		}
		a, held = d.c.EngageWalk(mobID, reach, now.Add(duelStandRetry))
		if !held || a.Kind() != botclient.ActMove || d.c.EngageStand() == (Point{}) {
			t.Errorf("after duelStandRetry: held %v kind %v stand %+v, want a walk to a new stand point", held, a.Kind(), d.c.EngageStand())
		}
	})
	t.Run("the foe moving searches at once", func(t *testing.T) {
		d := newDuelRig(t)
		d.allow = func(Point) bool { return false }
		d.c.EngageWalk(mobID, reach, now)
		d.allow = func(Point) bool { return true }
		*d.w.MotionOf(mobID) = botclient.StopAt(scenePoint(geotest.UBehind, 3, 0)) // 48 units: past SameDest
		a, held := d.c.EngageWalk(mobID, reach, now.Add(time.Millisecond))
		if !held || a.Kind() != botclient.ActMove || d.c.EngageStand() == (Point{}) {
			t.Errorf("foe moved: held %v kind %v stand %+v, want a walk at once", held, a.Kind(), d.c.EngageStand())
		}
	})
	t.Run("a chosen point that fails is chosen again", func(t *testing.T) {
		d := newDuelRig(t)
		a, held := d.c.EngageWalk(mobID, reach, now)
		first := d.c.EngageStand()
		if !held || a.Kind() != botclient.ActMove || first == (Point{}) {
			t.Fatalf("first search: held %v kind %v stand %+v, want a walk", held, a.Kind(), first)
		}
		d.allow = func(to Point) bool { return to != first }
		d.c.EngageWalk(mobID, reach, now.Add(time.Second))
		if got := d.c.EngageStand(); got == first {
			t.Errorf("the stand point %+v that fails moveOK is kept", got)
		}
		if d.c.Blacklisted(mobID, now.Add(time.Second)) {
			t.Error("a point that fails moveOK blacklists the foe")
		}
	})
	t.Run("a hold that starts while walking stays once", func(t *testing.T) {
		d := newDuelRig(t)
		a, _ := d.c.EngageWalk(mobID, reach, now)
		d.send(a, now)
		d.w.Apply(botclient.MoveToLocation{ObjectID: selfID, Dest: d.walker.Dest()}, now)
		if !d.w.Self.Moving(now.Add(time.Millisecond)) {
			t.Fatal("the bot does not walk")
		}
		d.allow = func(Point) bool { return false }
		later := now.Add(time.Second)
		a, held := d.c.EngageWalk(mobID, reach, later)
		if !held || a.Kind() != botclient.ActMove || a.Walk() {
			t.Fatalf("hold while walking: held %v kind %v walk %v, want the one move to where the bot stands", held, a.Kind(), a.Walk())
		}
		if want := botwire.EncodeMoveBackwardToLocation(d.walker.Standing(later), d.w.Self.Position(later)); !bytes.Equal(a.Payload(), want) {
			t.Error("the stay move is not to where the bot stands")
		}
		d.send(a, later)
		a, held = d.c.EngageWalk(mobID, reach, later.Add(time.Millisecond))
		if !held || a.Kind() != botclient.ActHold {
			t.Errorf("second decision of the hold: held %v kind %v, want nothing", held, a.Kind())
		}
	})
}

// TestEngageWalkUnreachable: a stand point the walker finds no route to
// blacklists the target, as one with no point at all.
func TestEngageWalkUnreachable(t *testing.T) {
	r := newRig(t, testNav(t), scenePoint(geotest.PocketOutside, 0, 0), nil, travelMap(), Hooks{})
	mobAt := scenePoint(geotest.PocketInside, 0, 0)
	r.mob(mobID, mobAt)
	r.w.Target = mobID
	reach := Reach{}
	mode, rng := reach.Stand()
	r.c.engage = engageState{id: mobID, mode: mode, rng: rng, stand: mobAt, standFor: mobAt}
	now := at(time.Second)
	a, held := r.c.EngageWalk(mobID, reach, now)
	if !held || a.Kind() != botclient.ActHold {
		t.Fatalf("EngageWalk = held %v kind %v, want a hold", held, a.Kind())
	}
	if !r.c.Blacklisted(mobID, now) {
		t.Errorf("an unreachable stand point does not blacklist the target (walker %v %q)", r.walker.Status(), r.walker.Failed())
	}
	if r.c.EngageTarget() != 0 {
		t.Error("the engage state outlives the blacklist")
	}
}
