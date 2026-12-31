package walk

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// causeRig is a walk under way, its first segment sent at t0: what
// TestWalkPlanCause changes before the walk plans once more.
type causeRig struct {
	*rig
	now     time.Time
	dest    Point
	purpose Purpose
	// first is the first segment's click.
	first Action
}

func (r *causeRig) goTo() Status {
	_, st := r.walk.GoTo(r.dest, 8, r.purpose, r.now)
	return st
}

// answer is the server's answer to the first segment.
func (r *causeRig) answer() {
	r.handleOne(r.t, segAnswer(moveOrigin(r.first.Payload()), moveTarget(r.first.Payload())), r.now)
}

// click is another rule's attack, sent.
func (r *causeRig) click() {
	var a Action
	a.SetKind(ActAttack)
	r.walk.Sent(a, r.now)
}

// TestWalkPlanCause checks the cause each route plan records (#1613): what
// came between the plan and the one before it, and the pending cause that
// holds when two things did.
func TestWalkPlanCause(t *testing.T) {
	other := Point{X: 1000, Y: 700}
	// overdue is past the wait for an unanswered segment's answer.
	overdue := walkAnswerWait + time.Second
	tests := []struct {
		name  string
		first Purpose
		event func(r *causeRig)
		want  botmetrics.PlanCause
	}{
		{name: "new goal", event: func(r *causeRig) {
			r.answer()
			r.stopAt(aheadStart, r.now)
			r.dest = other
			r.now = r.now.Add(overdue)
		}, want: botmetrics.CauseNewGoal},
		{name: "new follow slot", first: Follow, event: func(r *causeRig) {
			r.answer()
			r.stopAt(aheadStart, r.now)
			r.dest = other
			r.now = r.now.Add(overdue)
		}, want: botmetrics.CauseNewSlot},
		{name: "the same goal after another rule's click", event: func(r *causeRig) {
			r.answer()
			r.click()
			r.stopAt(aheadStart, r.now)
		}, want: botmetrics.CauseAfterClick},
		{name: "a click, then a new goal", event: func(r *causeRig) {
			r.answer()
			r.click()
			r.stopAt(aheadStart, r.now)
			r.dest = other
		}, want: botmetrics.CauseNewGoal},
		{name: "an unanswered segment", event: func(r *causeRig) {
			r.stopAt(aheadStart, r.now)
			r.now = r.now.Add(overdue)
		}, want: botmetrics.CauseWatchdog},
		{name: "a segment that no longer passes", event: func(r *causeRig) {
			r.answer()
			r.stopAt(aheadStart, r.now)
			// The rest of the route leads off the geodata.
			r.walk.seg, r.walk.route = segment{}, []Point{{X: -5000, Y: -5000}}
		}, want: botmetrics.CauseWatchdog},
		{name: "a new goal before the watchdog's drop", event: func(r *causeRig) {
			r.dest = other
			r.goTo()
			r.stopAt(aheadStart, r.now)
			r.now = r.now.Add(overdue)
		}, want: botmetrics.CauseNewGoal},
		{name: "a new goal before another rule's click", event: func(r *causeRig) {
			r.answer()
			r.dest = other
			r.goTo()
			r.click()
			r.stopAt(aheadStart, r.now)
		}, want: botmetrics.CauseNewGoal},
		{name: "the refused goal again", event: func(r *causeRig) {
			r.walk.unreachable(reasonNoRoute)
			r.goTo()
			r.stopAt(aheadStart, r.now)
			r.now = r.now.Add(walkRetry)
		}, want: botmetrics.CauseRefusedAgain},
		{name: "a change of purpose", event: func(r *causeRig) {
			r.answer()
			r.now = r.world.Self.Arrival().Add(positionTick)
			r.stopAt(aheadStart, r.now)
			r.purpose = Talk
		}, want: botmetrics.CauseOther},
		{name: "a server's stop off the segment", event: func(r *causeRig) {
			r.answer()
			r.handleOne(r.t, StopMove{ObjectID: selfID, Pos: aheadStart}, r.now)
		}, want: botmetrics.CauseOther},
		{name: "a click after the walk arrived", event: func(r *causeRig) {
			r.answer()
			r.stopAt(r.dest, r.now)
			r.now = r.now.Add(overdue)
			if st := r.goTo(); st != Arrived {
				r.t.Fatalf("status %v, want arrived", st)
			}
			r.click()
			r.stopAt(aheadStart, r.now)
		}, want: botmetrics.CauseOther},
		{name: "arrived after a click", event: func(r *causeRig) {
			r.answer()
			r.click()
			r.stopAt(r.dest, r.now)
			if st := r.goTo(); st != Arrived {
				r.t.Fatalf("status %v, want arrived", st)
			}
			r.stopAt(aheadStart, r.now)
		}, want: botmetrics.CauseOther},
		{name: "the bot's teleport", event: func(r *causeRig) {
			r.handleOne(r.t, TeleportToLocation{ObjectID: selfID, Pos: aheadStart, Fast: true}, r.now)
		}, want: botmetrics.CauseNewGoal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _, reg := newRig(t, testNav(t), aheadStart)
			r := &causeRig{rig: b, now: t0, dest: aheadDest, purpose: tt.first}
			a, st := b.walk.GoTo(r.dest, 8, r.purpose, r.now)
			if st != Walking || a.Kind() != ActMove {
				t.Fatalf("first walk %v kind %v", st, a.Kind())
			}
			if ok, err := b.send(a, r.now); !ok || err != nil {
				t.Fatalf("first move sent %v, %v", ok, err)
			}
			r.first = a
			before := reg.Collect(r.now).NavPlanCauses
			if before["new_goal"]+before["new_slot"] != 1 {
				t.Fatalf("first plan's causes %v", before)
			}
			tt.event(r)
			for range 3 {
				r.goTo()
				if reg.Collect(r.now).NavPlanMicros.Count > 1 {
					break
				}
				r.now = r.now.Add(time.Second)
			}
			s := reg.Collect(r.now)
			if s.NavPlanMicros.Count != 2 {
				t.Fatalf("plans %v timed %d, want two", s.NavPlans, s.NavPlanMicros.Count)
			}
			for name, n := range s.NavPlanCauses {
				want := before[name]
				if name == tt.want.String() {
					want++
				}
				if n != want {
					t.Fatalf("causes %v after %v, want one more %s", s.NavPlanCauses, before, tt.want)
				}
			}
		})
	}
}

// TestWalkPlanCauseOtherFloor checks that a leader on another floor of the
// same map cell is a new follow slot, as it starts a follow walk afresh
// (#1672), and is no new goal to another walk.
func TestWalkPlanCauseOtherFloor(t *testing.T) {
	under, deck := Point{X: 1520, Y: 2000}, Point{X: 1520, Y: 2000, Z: 256}
	for purpose, want := range map[Purpose]botmetrics.PlanCause{Follow: botmetrics.CauseNewSlot, Place: botmetrics.CauseOther} {
		w := floorNav(t)
		w.dest = under
		w.resetCause(deck, purpose)
		if w.cause != want {
			t.Errorf("purpose %v: cause %v, want %v", purpose, w.cause, want)
		}
	}
}

// TestWalkPlanLocatePlace checks that LocatePlace places a point as Locate
// does, on the layer nearest its height, and answers none off the navigation
// or without it.
func TestWalkPlanLocatePlace(t *testing.T) {
	b, _, _ := newRig(t, testNav(t), aheadStart)
	bare, _, _ := newRig(t, nil, aheadStart)
	above := Point{X: aheadDest.X, Y: aheadDest.Y, Z: 40}
	want, ok := b.walk.Locate(above)
	got, placed := b.walk.LocatePlace(above)
	if !ok || !placed || got.At != want.At || got.At.Z == above.Z || !b.nav.Hier.SameSCC(got.M, want.M) {
		t.Errorf("LocatePlace %v %v, want %v %v on the ground", got.At, placed, want.At, ok)
	}
	// Off the geodata, and on it in a cluster the navigation was not built
	// over.
	for _, off := range []Point{{X: -5000, Y: -5000}, {X: 30000, Y: 200}} {
		if p, ok := b.walk.LocatePlace(off); ok {
			t.Errorf("off the navigation: %v", p.At)
		}
	}
	if p, ok := bare.walk.LocatePlace(above); ok {
		t.Errorf("without navigation: %v", p.At)
	}
}
