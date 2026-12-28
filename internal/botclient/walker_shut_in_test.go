package botclient

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// shutOut is the i-th place outside the room, each 1050 units or more from
// the others, six to a row.
func shutOut(i int) Point {
	return Point{X: int32(1200 + 1100*(i%6)), Y: int32(8 + 1050*(i/6))}
}

// TestWalkerShutIn walks, one walk a minute, from a room shut by a closed
// door: the sixth place in a row whose walk ends for the door asks /unstuck
// (#1622).
func TestWalkerShutIn(t *testing.T) {
	n := buildShutNav(t, false)
	from := Point{X: 200, Y: 200}
	out := shutOut
	inside := Point{X: 500, Y: 500}
	type step struct {
		dest    Point
		purpose walkPurpose
		events  []Event
		open    bool
		siege   bool
		want    ActionKind
	}
	walk := func(dest Point, want ActionKind) step { return step{dest: dest, purpose: walkPlace, want: want} }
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
		return PartySmallWindowAll{LeaderID: leader, Members: []PartyMember{{ObjectID: selfID + 1, Name: "Abel"}}}
	}
	clan := PledgeShowMemberListAll{ClanID: 7, ClanHallID: 63}
	teleport := TeleportToLocation{ObjectID: selfID, Pos: from, Fast: true}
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
		{"a melee walk with a route does not", append(run(0, 5), step{dest: inside, purpose: walkMelee, want: ActMove}, asks(out(5)))},
		{"walks of other purposes count nothing", slices.Concat(
			each(run(0, 1), func(s *step) { s.purpose = walkMelee }),
			each(run(1, 2), func(s *step) { s.purpose = walkPickup }),
			each(run(2, 3), func(s *step) { s.purpose = walkRanged }),
			each(run(3, 4), func(s *step) { s.purpose = walkFlee }),
			each(run(4, 5), func(s *step) { s.purpose = walkIdle }),
			each(run(5, 6), func(s *step) { s.purpose = walkFollow }),
			each(run(6, 7), func(s *step) { s.purpose = walkTalk }),
			run(7, 12), []step{asks(out(12))},
		)},
		{"a teleport starts over", slices.Concat(run(0, 5), []step{with(ends(out(5)), teleport)}, run(6, 10), []step{asks(out(10))})},
		{"a door that opened lets the sixth walk", append(run(0, 5), step{dest: out(5), purpose: walkPlace, open: true, want: ActMove}, ends(out(6)))},
		{"a party member stays, and starts over once alone", slices.Concat(
			run(0, 5), []step{with(ends(out(5)), party(selfID+1))}, run(6, 8),
			[]step{with(ends(out(8)), PartySmallWindowDeleteAll{})}, run(9, 13), []step{asks(out(13))},
		)},
		{"the party's leader asks", append(append([]step{with(ends(out(0)), party(selfID))}, run(1, 5)...), asks(out(5)))},
		{"a bot whose clan holds a hall stays", append([]step{with(ends(out(0)), clan)}, run(1, 8)...)},
		{"a bot in a siege stays", each(run(0, 8), func(s *step) { s.siege = true })},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n.Doors.Set(41, true)
			b, _, _ := newNavBrain(t, n, Persona{}, from)
			now := t0
			for i, s := range tt.steps {
				now = now.Add(walkRetry)
				if s.siege {
					b.persona.PvP.Siege, b.pvp.siege.side, b.cfg.Travel = true, botwire.SiegeAttacker, &TravelMap{}
				}
				n.Doors.Set(41, !s.open)
				if err := b.handle(s.events, now); err != nil {
					t.Fatal(err)
				}
				a, _ := b.goTo(s.dest, 0, s.purpose, now)
				if a.kind != ActHold {
					if ok, err := b.send(a, now); !ok || err != nil {
						t.Fatalf("step %d: send: %v, %v", i, ok, err)
					}
				}
				if a.kind != s.want {
					t.Fatalf("step %d to %v: kind %v (%s), want %v", i, s.dest, a.kind, b.walk.reason, s.want)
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
	n := buildShutNav(t, false)
	b, _, reg := newNavBrain(t, n, Persona{}, Point{X: 200, Y: 200})
	now := t0
	var last walkStatus
	for i := range 9 {
		now = now.Add(walkRetry)
		a, st := walkStep(t, b, shutOut(i), now)
		last = st
		// Six places, then two more asks: the breaker's three.
		if want := i >= 5 && i < 8; (a.kind == ActUserCommand) != want {
			t.Fatalf("walk %d: kind %v, want an ask: %t", i, a.kind, want)
		}
		if a.kind == ActUserCommand && string(a.payload) != string(botwire.EncodeRequestUserCommand(userCommandEscape)) {
			t.Fatalf("walk %d: payload %x, want /unstuck", i, a.payload)
		}
	}
	if last != walkUnreachable || b.walk.reason != reasonDoor {
		t.Errorf("walk with the breaker open: status %v (%s), want unreachable for the door", last, b.walk.reason)
	}
	plans := reg.Collect(now.Add(time.Second)).NavPlans
	if door, isolated := plans[botmetrics.PlanDoor.String()], plans[botmetrics.PlanIsolated.String()]; door != 9 || isolated != 0 {
		t.Errorf("plans door %d isolated %d, want 9 and 0", door, isolated)
	}
}
