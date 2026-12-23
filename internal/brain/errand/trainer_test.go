package errand

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNewVisitOfKeepsTheObject holds that a visit made of an NPC in sight
// carries its object id, which Approach would otherwise look up again.
func TestNewVisitOfKeepsTheObject(t *testing.T) {
	v := NewVisitOf(30000, Point{X: 10, Y: 20, Z: 30}, 0x2000)
	if !v.Active() || v.NPCID() != 30000 || v.At() != (Point{X: 10, Y: 20, Z: 30}) || v.Obj() != 0x2000 {
		t.Errorf("visit = npc %d at %v obj %d, want 30000, the point and 0x2000", v.NPCID(), v.At(), v.Obj())
	}
}

// TestVisitSetters holds that the walk's aim and the stand point are the ones
// set, and that a nil Visit takes the calls and holds none.
func TestVisitSetters(t *testing.T) {
	v := NewVisit(30000, Point{X: 1})
	v.SetWalkAt(Point{X: 5})
	v.SetStand(Point{X: 6}, Point{X: 7}, true)
	if v.WalkAt() != (Point{X: 5}) || v.Stand() != (Point{X: 6}) || v.standFor != (Point{X: 7}) || !v.noLine {
		t.Errorf("visit = walkAt %v stand %v standFor %v noLine %v", v.WalkAt(), v.Stand(), v.standFor, v.noLine)
	}
	var nilVisit *Visit
	nilVisit.SetWalkAt(Point{X: 1})
	nilVisit.SetStand(Point{X: 1}, Point{X: 1}, true)
	if nilVisit.WalkAt() != (Point{}) {
		t.Error("a nil visit holds a walk")
	}
}

// TestWalkToIgnoresTheNPCInSight holds the difference to Approach: with the
// template in sight, WalkTo still walks to the spawn and sends no click, which
// the trainer's walk to the spawn of a template whose NPCs it shunned needs.
func TestWalkToIgnoresTheNPCInSight(t *testing.T) {
	r := newRig(t, testNav(t), Point{}, nil)
	r.world.Apply(botclient.NPCInfo{ObjectID: guide, NPCID: guideNPC, Pos: Point{X: 100}}, t0)
	v := NewVisit(guideNPC, Point{X: 2000})
	a, ok := r.visitor.WalkTo(&v, t0)
	if !ok || a.Kind() != ActMove {
		t.Errorf("WalkTo = %v %v, want a move toward the spawn", a.Kind(), ok)
	}
	if v.Obj() != 0 {
		t.Errorf("WalkTo picked object %d, want none", v.Obj())
	}
	w := NewVisit(guideNPC, Point{X: 100})
	if _, ok := r.visitor.Approach(&w, t0); !ok || w.Obj() != guide {
		t.Errorf("Approach = %v obj %d, want the NPC in sight picked", ok, w.Obj())
	}
}

// TestLeashAndNil holds that Leash is none without a party and that a nil
// Visitor takes WalkTo and Leash.
func TestLeashAndNil(t *testing.T) {
	r := newRig(t, nil, Point{}, nil)
	if got := r.visitor.Leash(t0); got != LeashNone {
		t.Errorf("Leash = %v, want none without a party", got)
	}
	var nilVisitor *Visitor
	v := NewVisit(guideNPC, Point{X: 1})
	if a, ok := nilVisitor.WalkTo(&v, t0); ok || a.Kind() != 0 {
		t.Errorf("WalkTo of a nil Visitor = %v %v", a.Kind(), ok)
	}
	if nilVisitor.Leash(t0) != LeashNone {
		t.Error("Leash of a nil Visitor is not none")
	}
	if TalkReach >= TalkRange || TalkReach <= 0 {
		t.Errorf("TalkReach %d, TalkRange %d", TalkReach, TalkRange)
	}
}
