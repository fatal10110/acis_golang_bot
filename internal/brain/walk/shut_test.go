package walk

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/door"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// shutNav is navigation over a walled room at the world origin whose only
// way out, east, is the closed door 41.
func shutNav(t *testing.T) *botclient.Nav {
	t.Helper()
	ter := &geotest.Terrain{}
	ter.Raise(40, 4, 40, 40, geotest.Wall).Raise(0, 40, 40, 40, geotest.Wall)
	n, err := buildTestNav(ter, navWindow(0, 0, 1, 0))
	if err != nil {
		t.Fatal(err)
	}
	doors, err := door.NewTable([]*door.Template{roomDoorAt(41, 40, 0, 3, false)})
	if err != nil {
		t.Fatal(err)
	}
	n.Doors = botclient.NewDoorTable(n.Engine, doors, discardLog())
	return n
}

// shutOut is the i-th place outside the room, each 1050 units or more from
// the others, six to a row.
func shutOut(i int) Point {
	return Point{X: int32(1200 + 1100*(i%6)), Y: int32(8 + 1050*(i/6))}
}

// TestWalkerShutIn walks, one walk a minute, from a room shut by a closed
// door: the sixth place in a row whose walk ends for the door asks /unstuck
// (#1622).
func TestWalkerShutIn(t *testing.T) {
	n := shutNav(t)
	from := Point{X: 200, Y: 200}
	out := shutOut
	inside := Point{X: 500, Y: 500}
	type step struct {
		dest    Point
		purpose Purpose
		events  []Event
		open    bool
		siege   bool
		want    ActionKind
	}
	walk := func(dest Point, want ActionKind) step { return step{dest: dest, purpose: Place, want: want} }
	ends := func(dest Point) step { return walk(dest, ActHold) }
	asks := func(dest Point) step { return walk(dest, ActUserCommand) }
	// run is one door-ended walk to each of the places from to to-1.
	run := func(from, to int) (steps []step) {
		for i := from; i < to; i++ {
			steps = append(steps, ends(out(i)))
		}
		return steps
	}
	each := func(steps []step, f func(*step)) []step {
		for i := range steps {
			f(&steps[i])
		}
		return steps
	}
	party := func(leader int32) Event {
		return botclient.PartySmallWindowAll{LeaderID: leader, Members: []botclient.PartyMember{{ObjectID: selfID + 1, Name: "Abel"}}}
	}
	clan := botclient.PledgeShowMemberListAll{ClanID: 7, ClanHallID: 63}
	teleport := botclient.TeleportToLocation{ObjectID: selfID, Pos: from, Fast: true}
	with := func(s step, e Event) step { s.events = []Event{e}; return s }

	tests := []struct {
		name  string
		steps []step
	}{
		{"the sixth place asks", append(run(0, 5), asks(out(5)))},
		{"one place asked again", slices.Repeat([]step{ends(out(0))}, 8)},
		{"places within 1000 count once", append(run(0, 5), ends(Point{X: out(4).X + 999, Y: 8}), ends(Point{X: out(4).X + 500, Y: 8}))},
		{"a place 1000 off counts", append(run(0, 5), asks(Point{X: out(4).X + 1000, Y: 8}))},
		{"a walk to a place with a route starts over", slices.Concat(run(0, 5), []step{walk(inside, ActMove)}, run(5, 10), []step{asks(out(10))})},
		{"a melee walk with a route does not", append(run(0, 5), step{dest: inside, purpose: Melee, want: ActMove}, asks(out(5)))},
		{"walks of other purposes count nothing", slices.Concat(
			each(run(0, 1), func(s *step) { s.purpose = Melee }),
			each(run(1, 2), func(s *step) { s.purpose = Pickup }),
			each(run(2, 3), func(s *step) { s.purpose = Ranged }),
			each(run(3, 4), func(s *step) { s.purpose = Flee }),
			each(run(4, 5), func(s *step) { s.purpose = Idle }),
			each(run(5, 6), func(s *step) { s.purpose = Follow }),
			each(run(6, 7), func(s *step) { s.purpose = Talk }),
			run(7, 12), []step{asks(out(12))},
		)},
		{"a teleport starts over", slices.Concat(run(0, 5), []step{with(ends(out(5)), teleport)}, run(6, 10), []step{asks(out(10))})},
		{"a door that opened lets the sixth walk", append(run(0, 5), step{dest: out(5), purpose: Place, open: true, want: ActMove}, ends(out(6)))},
		{"a party member stays, and starts over once alone", slices.Concat(
			run(0, 5), []step{with(ends(out(5)), party(selfID+1))}, run(6, 8),
			[]step{with(ends(out(8)), botclient.PartySmallWindowDeleteAll{})}, run(9, 13), []step{asks(out(13))},
		)},
		{"the party's leader asks", append(append([]step{with(ends(out(0)), party(selfID))}, run(1, 5)...), asks(out(5)))},
		{"a bot whose clan holds a hall stays", append([]step{with(ends(out(0)), clan)}, run(1, 8)...)},
		{"a bot in a siege stays", each(run(0, 8), func(s *step) { s.siege = true })},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n.Doors.Set(41, true)
			b, _, _ := newRig(t, n, from)
			siege := false
			b.walk.hooks.InSiege = func() bool { return siege }
			now := t0
			for i, s := range tt.steps {
				now = now.Add(walkRetry)
				siege = s.siege
				n.Doors.Set(41, !s.open)
				if err := b.handle(s.events, now); err != nil {
					t.Fatal(err)
				}
				a, _ := b.walk.GoTo(s.dest, 0, s.purpose, now)
				if a.Kind() != ActHold {
					if ok, err := b.send(a, now); !ok || err != nil {
						t.Fatalf("step %d: send: %v, %v", i, ok, err)
					}
				}
				if a.Kind() != s.want {
					t.Fatalf("step %d to %v: kind %v (%s), want %v", i, s.dest, a.Kind(), b.walk.reason, s.want)
				}
				if s.want == ActMove {
					// The next step starts from the room again: the
					// teleport event would start the run over.
					b.walk.seg, b.walk.route = segment{}, nil
				}
			}
		})
	}
}

// TestWalkerShutInPlan counts the plan that asked /unstuck for closed doors
// as ended for a door, not as isolated ground, and ends the walk for the
// door while the breaker is open.
func TestWalkerShutInPlan(t *testing.T) {
	n := shutNav(t)
	b, _, reg := newRig(t, n, Point{X: 200, Y: 200})
	now := t0
	var last Status
	for i := range 9 {
		now = now.Add(walkRetry)
		a, st := walkStep(t, b, shutOut(i), now)
		last = st
		// Six places, then two more asks: the breaker's three.
		if want := i >= 5 && i < 8; (a.Kind() == ActUserCommand) != want {
			t.Fatalf("walk %d: kind %v, want an ask: %t", i, a.Kind(), want)
		}
		if a.Kind() == ActUserCommand && string(a.Payload()) != string(botwire.EncodeRequestUserCommand(userCommandEscape)) {
			t.Fatalf("walk %d: payload %x, want /unstuck", i, a.Payload())
		}
	}
	if last != Unreachable || b.walk.reason != reasonDoor {
		t.Errorf("walk with the breaker open: status %v (%s), want unreachable for the door", last, b.walk.reason)
	}
	plans := reg.Collect(now.Add(time.Second)).NavPlans
	if door, isolated := plans[botmetrics.PlanDoor.String()], plans[botmetrics.PlanIsolated.String()]; door != 9 || isolated != 0 {
		t.Errorf("plans door %d isolated %d, want 9 and 0", door, isolated)
	}
}
