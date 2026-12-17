package walk

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/door"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// aheadStart and aheadDest are the ends of a follow walk on the open flat
// ground east of the origin, clear of the region's edge at Y 0: segments
// of at most movingSegment, every corner between them open to its fan.
var aheadStart, aheadDest = Point{X: 16, Y: 200}, Point{X: 1000, Y: 300}

// followStep is one decision of a follow walk to dest: the walker's packet,
// sent through the brain's pacer when there is one.
func followStep(t *testing.T, b *rig, dest Point, now time.Time) (Action, Status) {
	t.Helper()
	a, st := b.walk.GoTo(dest, 0, Follow, now)
	if a.Kind() != ActHold {
		if ok, err := b.send(a, now); !ok || err != nil {
			t.Fatalf("send %v at %v: sent %v, %v", a.Kind(), now.Sub(t0), ok, err)
		}
	}
	return a, st
}

// aheadWalk is a brain on the open flat ground whose follow walk to
// aheadDest sent its first segment at t0, answered at t0+wakeAnswerLag, with
// the regular tick a minute away; first is that segment, at when its
// click-ahead is due.
func aheadWalk(t *testing.T) (b *rig, reg *botmetrics.Registry, first segment, at time.Time) {
	t.Helper()
	b, _, reg = newRig(t, testNav(t), aheadStart)
	a, st := followStep(t, b, aheadDest, t0)
	if st != Walking || a.Kind() != ActMove {
		t.Fatalf("first decision: status %v kind %v (%s), want a move", st, a.Kind(), b.walk.reason)
	}
	if len(b.walk.route) < 2 {
		t.Fatalf("route %v, want a corner", b.walk.route)
	}
	b.handleOne(t, segAnswer(moveOrigin(a.Payload()), moveTarget(a.Payload())), t0.Add(wakeAnswerLag))
	b.nextTick, b.reactAt = t0.Add(time.Minute), time.Time{}
	s := &b.world.Self
	return b, reg, b.walk.seg, s.Arrival().Add(-aheadLead(s))
}

// aheadSent is aheadWalk with the click-ahead sent at at.
func aheadSent(t *testing.T) (b *rig, reg *botmetrics.Registry, prev segment, at time.Time) {
	t.Helper()
	b, reg, prev, at = aheadWalk(t)
	if a, _ := followStep(t, b, aheadDest, at); a.Kind() != ActMove {
		t.Fatalf("click-ahead at %v: %v, want a move", at.Sub(t0), a.Kind())
	}
	return b, reg, prev, at
}

// TestClickAheadAtCheckedCorner checks a click-ahead (#308): the walk wakes
// lead before the segment's modeled end, holds before then, and clicks the
// next waypoint while the bot still moves, from its dead-reckoned position,
// with no standstill gate or layer snap; it idles zero and the route goes on
// from the next waypoint.
func TestClickAheadAtCheckedCorner(t *testing.T) {
	b, reg, first, at := aheadWalk(t)
	w, s := b.walk, &b.world.Self
	w1, w2 := w.route[0], w.route[1]
	if got := b.decisionAt(); !got.Equal(at) {
		t.Fatalf("decision at %v, want the click-ahead at %v", got.Sub(t0), at.Sub(t0))
	}
	if a, _ := followStep(t, b, aheadDest, at.Add(-time.Millisecond)); a.Kind() != ActHold {
		t.Fatalf("%v sent before the click-ahead time", a.Kind())
	}
	if !s.Moving(at) {
		t.Fatal("the bot must still move at the click-ahead time")
	}
	pos := s.Position(at)
	a, st := followStep(t, b, aheadDest, at)
	if st != Walking || a.Kind() != ActMove {
		t.Fatalf("click-ahead: status %v kind %v, want a move", st, a.Kind())
	}
	if got := moveTarget(a.Payload()); got != w2 {
		t.Errorf("click-ahead to %+v, want the next waypoint %+v", got, w2)
	}
	if got := moveOrigin(a.Payload()); got != pos {
		t.Errorf("click-ahead origin %+v, want the dead-reckoned %+v", got, pos)
	}
	if !w.seg.ahead || w.prev.to != w1 || w.prev.sentAt != first.sentAt || len(w.route) == 0 || w.route[0] != w2 {
		t.Errorf("after the click: seg %+v prev %+v route %v, want a click-ahead after the first segment, route from %+v", w.seg, w.prev, w.route, w2)
	}
	line := segment{fan0: first.origin, fan1: w1}
	if horizontal2(w.seg.fan1, w1) != 0 || horizontal2(w.seg.fan0, w1) == 0 || !line.inFan(w.seg.fan0) {
		t.Errorf("fan %+v..%+v, want the last stretch before %+v", w.seg.fan0, w.seg.fan1, w1)
	}
	snap := reg.Collect(at)
	if snap.NavWalkIdleMillis.Count != 1 || snap.NavWalkIdleMillis.Max != 0 || snap.NavSegments != 2 {
		t.Errorf("idle %+v segments %d, want one zero idle and two segments", snap.NavWalkIdleMillis, snap.NavSegments)
	}
	// The server takes each click where the bot's model has it and walks
	// on: the walk arrives, every later corner clicked ahead too.
	now, ahead := at, 1
	for i := 0; ; i++ {
		if i > 20 {
			t.Fatal("no arrival after 20 decisions")
		}
		if a.Kind() == ActMove {
			answerAt := now.Add(wakeAnswerLag)
			b.handleOne(t, segAnswer(s.Position(answerAt), moveTarget(a.Payload())), answerAt)
		}
		now = b.decisionAt()
		if a, st = followStep(t, b, aheadDest, now); st == Arrived {
			break
		}
		if a.Kind() == ActMove && w.seg.ahead {
			ahead++
		}
	}
	snap = reg.Collect(now)
	if snap.NavBlocked+snap.NavDesync != 0 {
		t.Errorf("blocked %d desync %d, want none", snap.NavBlocked, snap.NavDesync)
	}
	if want := int(snap.NavSegments) - 1; ahead != want {
		t.Errorf("%d click-aheads over %d segments, want one at every corner", ahead, snap.NavSegments)
	}
}

// TestClickAheadRefused checks that no click goes out early where the
// walker may not click ahead. A corner refused for good (a failing fan
// line, a door on either segment, water on the next segment or the bot's
// own move wet) marks the segment, and the next segment goes out from
// standstill at the end plus a tick; a passing state of the bot (casting,
// swinging, sitting) holds the click without marking it.
func TestClickAheadRefused(t *testing.T) {
	tests := []struct {
		name string
		// setup changes the walk in flight before its click-ahead is due.
		setup func(t *testing.T, b *rig)
		// marked is whether the segment is refused for good.
		marked bool
	}{
		{
			name: "a fan line fails",
			setup: func(_ *testing.T, b *rig) {
				w := b.walk
				c := along(w.seg, 1-40/segLen(w.seg))
				// A column the lines from the fan's start cross, not the
				// planned segment's: as a blocked stop on another route
				// would leave.
				w.plan.Avoid.AddLine(toLoc(Point{X: c.X, Y: c.Y + 40}), toLoc(Point{X: c.X, Y: c.Y - 40}))
			},
			marked: true,
		},
		{
			name:   "a door on the segment in flight",
			setup:  func(t *testing.T, b *rig) { withDoorAt(t, b, along(b.walk.seg, 0.5)) },
			marked: true,
		},
		{
			name: "a door on the next segment",
			setup: func(t *testing.T, b *rig) {
				w := b.walk
				withDoorAt(t, b, midpoint(w.seg.to, w.route[1]))
			},
			marked: true,
		},
		{
			name: "water on the next segment",
			setup: func(_ *testing.T, b *rig) {
				w := b.walk
				n := *w.nav
				n.Water = nav.NewWater([]nav.WaterBox{waterAt(midpoint(w.seg.to, w.route[1]))})
				w.nav = &n
			},
			marked: true,
		},
		{
			name: "the bot's own move wet",
			setup: func(_ *testing.T, b *rig) {
				s := &b.world.Self
				water := nav.NewWater([]nav.WaterBox{waterAt(along(b.walk.seg, 0.5))})
				// The answer again, now over water the bot swims at half its run
				// speed: the world re-times the move in flight.
				b.world.SetWater(water)
				s.SwimSpeed = s.RunSpeed / 2
				b.world.Apply(segAnswer(b.walk.seg.origin, b.walk.seg.to), t0.Add(wakeAnswerLag))
				if !s.Move().Wet() {
					t.Fatal("the move in flight is dry")
				}
			},
			marked: true,
		},
		{
			name:  "casting",
			setup: func(_ *testing.T, b *rig) { b.castUntil(t0.Add(wakeAnswerLag), b.world.Self.Arrival()) },
		},
		{
			name: "swinging",
			setup: func(t *testing.T, b *rig) {
				// The swing stops the bot where it stands; the move goes on, as
				// another rule's click after the swing would. The swing ends with
				// the move.
				s := &b.world.Self
				now := s.Arrival().Add(-b.world.SwingLength())
				if now.Before(t0.Add(wakeAnswerLag)) {
					t.Fatal("the segment is shorter than a swing")
				}
				pos := s.Position(now)
				b.world.Apply(botwire.Attack{AttackerID: selfID, Pos: pos}, now)
				b.world.Apply(MoveToLocation{ObjectID: selfID, Origin: pos, Dest: segAnswer(pos, b.walk.seg.to).Dest}, now)
			},
		},
		{
			name:  "sitting",
			setup: func(_ *testing.T, b *rig) { b.world.Self.Sitting = true },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _, _, _ := aheadWalk(t)
			w, s := b.walk, &b.world.Self
			w1 := w.route[0]
			tt.setup(t, b)
			at := s.Arrival().Add(-aheadLead(s))
			if !s.Moving(at) {
				t.Fatal("the bot must still move at the click-ahead time")
			}
			if a, _ := followStep(t, b, aheadDest, at); a.Kind() != ActHold {
				t.Fatalf("%v sent early", a.Kind())
			}
			if w.seg.noAhead != tt.marked {
				t.Fatalf("segment marked %v, want %v", w.seg.noAhead, tt.marked)
			}
			if !tt.marked {
				return
			}
			due := s.Arrival().Add(positionTick)
			if got := b.decisionAt(); !got.Equal(due) {
				t.Fatalf("decision at %v, want the end plus a tick %v", got.Sub(t0), due.Sub(t0))
			}
			a, _ := followStep(t, b, aheadDest, due)
			if a.Kind() != ActMove || moveOrigin(a.Payload()) != w1 || w.seg.ahead {
				t.Errorf("at the end plus a tick: %v from %+v ahead %v, want a standstill segment from %+v", a.Kind(), moveOrigin(a.Payload()), w.seg.ahead, w1)
			}
		})
	}
}

// withDoorAt gives b's walker a door table holding one open door over p, so
// the shared engine stays as built.
func withDoorAt(t *testing.T, b *rig, p Point) {
	t.Helper()
	tmpl := geotest.CorridorDoor()
	x0, x1 := int(p.X)-8, int(p.X)+7
	y0, y1 := int(p.Y)-8, int(p.Y)+7
	tmpl.Opened = true
	tmpl.Position = location.Location{X: int(p.X), Y: int(p.Y), Z: geotest.Ground}
	tmpl.Coordinates = []location.Point{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}
	doors, err := door.NewTable([]*door.Template{tmpl})
	if err != nil {
		t.Fatal(err)
	}
	w := b.walk
	n := *w.nav
	n.Doors = botclient.NewDoorTable(n.Engine, doors, discardLog())
	w.nav = &n
	if !n.Doors.Crosses(midpoint(p, Point{X: p.X - 16, Y: p.Y}), midpoint(p, Point{X: p.X + 16, Y: p.Y})) {
		t.Fatalf("the door at %+v has no footprint", p)
	}
}

// waterAt is a small water zone around p, from below the ground to above
// the bot.
func waterAt(p Point) nav.WaterBox {
	return nav.WaterBox{X1: int(p.X) - 20, Y1: int(p.Y) - 20, X2: int(p.X) + 20, Y2: int(p.Y) + 20, MinZ: int(p.Z) - 50, MaxZ: int(p.Z) + 50}
}

// midpoint is the point halfway between a and b.
func midpoint(a, b Point) Point {
	return Point{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2, Z: (a.Z + b.Z) / 2}
}

// TestClickAheadUCorners walks around the U, whose corners hug its walls:
// every fan there fails, so every segment goes out from standstill.
func TestClickAheadUCorners(t *testing.T) {
	from, dest := scenePoint(geotest.UInside, 0, 0), scenePoint(geotest.UBehind, 0, 0)
	b, _, _ := newRig(t, testNav(t), from)
	w, s := b.walk, &b.world.Self
	now := t0
	var refused int
	for i := 0; ; i++ {
		if i > 60 {
			t.Fatal("no arrival after 60 decisions")
		}
		a, st := walkStep(t, b, dest, now)
		if st == Arrived {
			break
		}
		if a.Kind() != ActMove || w.seg.ahead {
			t.Fatalf("decision %d: %v ahead %v, want a standstill move", i, a.Kind(), w.seg.ahead)
		}
		b.handleOne(t, segAnswer(moveOrigin(a.Payload()), moveTarget(a.Payload())), now)
		if len(w.route) >= 2 {
			at := s.Arrival().Add(-aheadLead(s))
			if a, _ := walkStep(t, b, dest, at); a.Kind() != ActHold {
				t.Fatalf("segment %d: %v sent ahead at a wall-hugging corner", i, a.Kind())
			}
			if w.seg.noAhead {
				refused++
			}
		}
		now = s.Arrival().Add(positionTick)
	}
	if refused == 0 {
		t.Error("no fan was checked: the route has no corner")
	}
}

// TestClickAheadAnswers feeds the server's answers to a click-ahead, and the
// previous segment's last packets arriving after it went out, and checks
// what the walker charges and where it goes on from.
func TestClickAheadAnswers(t *testing.T) {
	tests := []struct {
		name string
		// events are the server's packets after the click, given the
		// previous segment and the click's dead-reckoned origin pos.
		events func(prev, seg segment, pos Point) []Event
		// blocked is the blocked stops counted; route whether the walk
		// still follows its route; inFlight whether the click is still
		// the segment in flight; from where the server took it.
		blocked  uint64
		route    bool
		inFlight bool
		from     func(prev segment, pos Point) Point
	}{
		{
			name:     "answer from the fan",
			events:   func(_, seg segment, pos Point) []Event { return []Event{segAnswer(pos, seg.to)} },
			route:    true,
			inFlight: true,
			from:     func(_ segment, pos Point) Point { return pos },
		},
		{
			name:     "answer from the previous end: the click came after the arrival",
			events:   func(prev, seg segment, _ Point) []Event { return []Event{segAnswer(prev.to, seg.to)} },
			route:    true,
			inFlight: true,
			from:     func(prev segment, _ Point) Point { return prev.to },
		},
		{
			name: "answer off the fan: stop following the route",
			events: func(prev, seg segment, _ Point) []Event {
				return []Event{segAnswer(along(prev, 1.0/3), seg.to)}
			},
			inFlight: true,
			from:     func(prev segment, _ Point) Point { return along(prev, 1.0/3) },
		},
		{
			name: "stale blocked stop of the previous segment, then the click from the stop",
			events: func(prev, seg segment, _ Point) []Event {
				stop := along(prev, 0.5)
				return []Event{MoveToLocation{ObjectID: selfID, Origin: stop, Dest: stop}, segAnswer(stop, seg.to)}
			},
			blocked:  1,
			inFlight: true,
			from:     func(prev segment, _ Point) Point { return along(prev, 0.5) },
		},
		{
			name: "stale sticky-block arrival of the previous segment",
			events: func(prev, seg segment, _ Point) []Event {
				end := prev.to
				end.Z += defaultCollisionHeight
				return []Event{MoveToLocation{ObjectID: selfID, Origin: end, Dest: end}, segAnswer(prev.to, seg.to)}
			},
			route:    true,
			inFlight: true,
			from:     func(prev segment, _ Point) Point { return prev.to },
		},
		{
			name: "stale StopMove at the previous end",
			events: func(prev, _ segment, _ Point) []Event {
				return []Event{StopMove{ObjectID: selfID, Pos: prev.to}}
			},
			route:    true,
			inFlight: true,
			from:     func(prev segment, _ Point) Point { return prev.to },
		},
		{
			name: "stale StopMove short of the previous end drops the route",
			events: func(prev, _ segment, _ Point) []Event {
				return []Event{StopMove{ObjectID: selfID, Pos: along(prev, 0.5)}}
			},
		},
		{
			name: "sticky-block arrival of the click is its arrival",
			events: func(_, seg segment, pos Point) []Event {
				end := seg.to
				end.Z += defaultCollisionHeight
				return []Event{segAnswer(pos, seg.to), MoveToLocation{ObjectID: selfID, Origin: end, Dest: end}}
			},
			route:    true,
			inFlight: true,
			from:     func(_ segment, pos Point) Point { return pos },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, reg, prev, at := aheadSent(t)
			w := b.walk
			seg := w.seg
			pos := b.world.Self.Position(at.Add(wakeAnswerLag))
			var want nav.Avoid
			if tt.blocked > 0 {
				stop := toLoc(along(prev, 0.5))
				want.AddLine(stop, w.plan.BlockedEnd(toLoc(prev.from), toLoc(prev.to), stop))
			}
			for _, ev := range tt.events(prev, seg, pos) {
				b.handleOne(t, ev, at.Add(wakeAnswerLag))
			}
			if s := reg.Collect(at); s.NavBlocked != tt.blocked || s.NavDesync != 0 {
				t.Errorf("blocked %d desync %d, want %d and none", s.NavBlocked, s.NavDesync, tt.blocked)
			}
			if got := w.plan.Avoid.Len(); got != want.Len() {
				t.Errorf("%d avoided columns, want %d: the previous segment's refused part", got, want.Len())
			}
			if got := len(w.route) > 0; got != tt.route {
				t.Errorf("route %v, want followed %v", w.route, tt.route)
			}
			if got := !w.seg.sentAt.IsZero(); got != tt.inFlight {
				t.Fatalf("segment in flight %v, want %v", got, tt.inFlight)
			}
			if !tt.inFlight {
				return
			}
			if w.seg.answered {
				if from := tt.from(prev, pos); horizontal2(w.seg.from, from) != 0 {
					t.Errorf("segment from %+v, want the server's origin %+v", w.seg.from, from)
				}
			}
		})
	}
}

// along is the point a fraction f of the way along seg's line from its
// server origin to its end.
func along(seg segment, f float64) Point {
	from := seg.origin
	return Point{
		X: from.X + int32(math.Round(f*float64(seg.to.X-from.X))),
		Y: from.Y + int32(math.Round(f*float64(seg.to.Y-from.Y))),
		Z: seg.to.Z,
	}
}

// segLen is seg's horizontal length from its server origin.
func segLen(seg segment) float64 { return math.Sqrt(float64(horizontal2(seg.origin, seg.to))) }
