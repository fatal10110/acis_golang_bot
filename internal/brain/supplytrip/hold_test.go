package supplytrip

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestScrollWaitsBehindACast holds the Scroll of Escape's read: the server queues an
// item cast behind a cast or a stand-up (item_skill_cast.go itemAICastBusy), so the
// row holds, sending nothing, while another cast runs and storeStandSettle after the
// bot stood up, and stands a sitting bot up first.
func TestScrollWaitsBehindACast(t *testing.T) {
	setup := func() *env {
		e := newEnv(t, 0, Point{X: 4500}, townGates(), nil)
		e.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000070, TemplateID: scrollOfEscape, Count: 1}}}, t0)
		e.started(CauseRunOut)
		return e
	}
	e := setup()
	e.w.Apply(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: 1177, HitTime: 4 * time.Second}, t0)
	if a, ok := e.s.Rule(t0); !ok || a.Kind() != 0 {
		t.Fatalf("while a cast runs: Rule = %v %v, want a hold", a.Kind(), ok)
	}
	if a, ok := e.s.Rule(t0.Add(5 * time.Second)); !ok || a.Kind() != botclient.ActUseItem || a.Item() != scrollOfEscape {
		t.Fatalf("after the cast: Rule = %v %v, want the scroll's use", a.Kind(), ok)
	}

	e = setup()
	stood := t0.Add(time.Second)
	e.s.d.StoodAt = func() time.Time { return stood }
	if a, ok := e.s.Rule(stood.Add(storeStandSettle - time.Millisecond)); !ok || a.Kind() != 0 {
		t.Fatalf("right after a stand-up: Rule = %v %v, want a hold", a.Kind(), ok)
	}
	if a, ok := e.s.Rule(stood.Add(storeStandSettle)); !ok || a.Kind() != botclient.ActUseItem {
		t.Fatalf("after the settle: Rule = %v %v, want the scroll's use", a.Kind(), ok)
	}

	e = setup()
	e.w.Self.Sitting = true
	if a, ok := e.s.Rule(t0); !ok || a.Kind() != botclient.ActSitStand {
		t.Fatalf("sitting: Rule = %v %v, want the stand-up", a.Kind(), ok)
	}
}

// TestErrandDropEndsTheGatekeeperTrip holds Drop of a supply trip that carries a
// gatekeeper trip: both end at once, as a teleport that cut them short would, with no
// gatekeeper shunned.
func TestErrandDropEndsTheGatekeeperTrip(t *testing.T) {
	e := gateEnv(t, 5000)
	e.started(CauseRunOut)
	e.s.town = eastTown
	if !e.s.planTown(t0) || !e.tr.Active() {
		t.Fatal("no gatekeeper trip planned")
	}
	now := at(time.Minute)
	e.s.Errand(func() time.Time { return now }).Drop()
	if e.tr.Active() || e.s.Active() || !e.s.endedAt.Equal(now) {
		t.Errorf("after Drop: gatekeeper trip %v, supply trip %v, ended %v, want both over at %v", e.tr.Active(), e.s.Active(), e.s.endedAt, now)
	}
	if e.tr.Shunned(0, now) {
		t.Error("the gatekeeper is shunned by a drop")
	}
}

// TestEndKeepsTheGateAndTheCheck holds what a trip's end leaves: the town preparation
// gate its arrival armed and the time the triggers are read next, and nothing of the
// trip itself.
func TestEndKeepsTheGateAndTheCheck(t *testing.T) {
	s := rig(t)
	s.since, s.cause, s.walk, s.gate, s.goal = t0, CauseGear, true, true, Point{X: 1}
	s.escapeAt, s.town = t0, Point{X: 2}
	s.checkAt, s.prep = t0.Add(time.Minute), prep{armed: true, rounds: 3}
	s.end(t0.Add(time.Second))
	if s.Active() || s.cause != CauseNone || s.walk || s.gate || s.goal != (Point{}) || !s.escapeAt.IsZero() || s.town != (Point{}) {
		t.Errorf("a trip's state outlived its end: %+v", s)
	}
	if !s.endedAt.Equal(t0.Add(time.Second)) || !s.checkAt.Equal(t0.Add(time.Minute)) || !s.prep.armed || s.prep.rounds != 3 {
		t.Errorf("endedAt %v checkAt %v prep %+v, want the end, the check and the gate kept", s.endedAt, s.checkAt, s.prep)
	}
}
