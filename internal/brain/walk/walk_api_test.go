package walk

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestWalkSentEntry checks what the kernel's sent list tells the walker: every
// /unstuck counts against the shared breaker (the walker's or not), a walker
// segment or a talk click counts NavSegment, and any other move does neither.
func TestWalkSentEntry(t *testing.T) {
	n := testNav(t)
	from, dest := scenePoint(geotest.UInside, 0, 0), scenePoint(geotest.UBehind, 0, 0)
	userCommand := func(walker bool) Action {
		a := escapeAction()
		a.SetWalk(walker)
		return a
	}
	tests := []struct {
		name string
		// plan arms the walker's segment: a walk move goes out as GoTo returned it.
		plan     bool
		act      func(planned Action) Action
		segments uint64
		// asks is how many /unstuck the breaker holds; byWalker whether the last
		// was the walker's.
		asks     int
		byWalker bool
	}{
		{name: "a segment of the walk", plan: true, act: func(p Action) Action { return p }, segments: 1},
		{name: "a talk click", act: func(Action) Action { return talkAction(7, from) }, segments: 1},
		{name: "another rule's move", act: func(Action) Action { return moveAction(dest, from) }},
		{name: "the walker's /unstuck", act: func(Action) Action { return userCommand(true) }, asks: 1, byWalker: true},
		{name: "another rule's /unstuck", act: func(Action) Action { return userCommand(false) }, asks: 1},
		{name: "an attack", act: func(Action) Action { return attackAction(9) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _, reg := newRig(t, n, from)
			var planned Action
			if tt.plan {
				a, st := b.walk.GoTo(dest, 0, Place, t0)
				if st != Walking || a.Kind() != ActMove {
					t.Fatalf("plan: status %v kind %v (%s), want a move", st, a.Kind(), b.walk.reason)
				}
				planned = a
			}
			a := tt.act(planned)
			if ok, err := b.send(a, t0); !ok || err != nil {
				t.Fatalf("send %v: %v %v", a.Kind(), ok, err)
			}
			if s := reg.Collect(t0); s.NavSegments != tt.segments {
				t.Errorf("NavSegments %d, want %d", s.NavSegments, tt.segments)
			}
			esc := b.walk.Escape()
			if esc.count != tt.asks || tt.asks > 0 && esc.ByWalker() != tt.byWalker {
				t.Errorf("breaker holds %d asks (walker %v), want %d (walker %v)", esc.count, esc.ByWalker(), tt.asks, tt.byWalker)
			}
		})
	}
}

// TestWalkBreaker checks the breaker's window: escapeTries asks open it for
// escapeEvery from the first, a landing opens it for escapeEvery from the
// landing, and it closes again after.
func TestWalkBreaker(t *testing.T) {
	var e Breaker
	for i := range escapeTries {
		if e.Open(at(time.Duration(i) * time.Second)) {
			t.Fatalf("open before ask %d", i+1)
		}
		e.Asked(at(time.Duration(i)*time.Second), i%2 == 0)
	}
	if !e.Open(at(escapeEvery - time.Second)) {
		t.Error("closed within escapeEvery of the first ask after escapeTries asks")
	}
	if e.Open(at(escapeEvery)) {
		t.Error("open escapeEvery after the first ask")
	}
	e.Landed(at(time.Hour))
	if !e.Open(at(time.Hour+escapeEvery-time.Second)) || e.Open(at(time.Hour+escapeEvery)) {
		t.Error("a landing must open the breaker for escapeEvery exactly")
	}
}

// TestWalkEdgeCross checks the first frame at which the watched opponent's walk
// crosses the arena margin: none without an opponent or one standing still,
// the first frame held tells for otherwise, none when it never does.
func TestWalkEdgeCross(t *testing.T) {
	w := newTestWorld(t)
	w.Apply(MoveToLocation{ObjectID: npcID, Origin: Point{X: 1000}, Dest: Point{X: 3000}}, t0)
	walking := w.Objects[npcID]
	still := w.Objects[pcID]
	frame := time.Second / FrameRate
	end := walking.Move().End()
	if !walking.Moving(t0) || !end.After(t0.Add(frame)) {
		t.Fatalf("fixture: the opponent moves until %v", end.Sub(t0))
	}
	tests := []struct {
		name    string
		watched *botclient.Object
		held    func(t time.Time) bool
		want    time.Time
	}{
		{"no opponent", nil, func(time.Time) bool { return true }, time.Time{}},
		{"standing still", still, func(time.Time) bool { return true }, time.Time{}},
		{"held at the first frame", walking, func(time.Time) bool { return true }, t0.Add(frame)},
		{"held from the fourth frame", walking, func(t time.Time) bool { return !t.Before(t0.Add(4 * frame)) }, t0.Add(4 * frame)},
		{"never held", walking, func(time.Time) bool { return false }, time.Time{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := EdgeCross(t0, tt.watched, tt.held); !got.Equal(tt.want) {
				t.Errorf("EdgeCross = %v, want %v", got.Sub(t0), tt.want.Sub(t0))
			}
		})
	}
}

// TestWalkHooks checks each hook of a feature above the walker: a sitting bot
// stands through Stand (none without it), the karma and siege areas become the
// planner's avoided area, and LeaveWater tells Dry for a bot out of water and
// waits out StoodAt before it reads a scroll.
func TestWalkHooks(t *testing.T) {
	n := testNav(t)
	from, dest := scenePoint(geotest.UInside, 0, 0), scenePoint(geotest.UBehind, 0, 0)
	t.Run("stand", func(t *testing.T) {
		for _, withHook := range []bool{true, false} {
			b, _, _ := newRig(t, n, from)
			b.world.Self.Sitting = true
			if !withHook {
				b.walk.hooks.Stand = nil
			}
			a, st := b.walk.GoTo(dest, 0, Place, t0)
			if want := withHook; (a.Kind() == ActSitStand) != want || st != Walking {
				t.Errorf("hook %v: kind %v status %v, want a stand-up %v", withHook, a.Kind(), st, want)
			}
		}
	})
	t.Run("areas", func(t *testing.T) {
		karma := func(x, y int) bool { return false }
		siege := func(x, y int) bool { return false }
		for _, tc := range []struct {
			name         string
			karma, siege bool
			avoided      bool
		}{{"none", false, false, false}, {"karma", true, false, true}, {"siege", false, true, true}, {"both", true, true, true}} {
			t.Run(tc.name, func(t *testing.T) {
				b, _, _ := newRig(t, n, from)
				var gotPos, gotDest Point
				if tc.karma {
					b.walk.hooks.KarmaArea = func(pos, d Point) func(x, y int) bool { gotPos, gotDest = pos, d; return karma }
				}
				if tc.siege {
					b.walk.hooks.SiegeArea = func(pos, d Point, _ time.Time) func(x, y int) bool { return siege }
				}
				if a, st := b.walk.GoTo(dest, 0, Place, t0); st != Walking || a.Kind() != ActMove {
					t.Fatalf("status %v kind %v (%s), want a move", st, a.Kind(), b.walk.reason)
				}
				if got := b.walk.plan.Avoid.Area != nil; got != tc.avoided {
					t.Errorf("area set %v, want %v", got, tc.avoided)
				}
				if tc.karma && (gotDest != dest || horizontal2(gotPos, from) > Slop*Slop) {
					t.Errorf("KarmaArea(%+v, %+v), want the walk from %+v to %+v", gotPos, gotDest, from, dest)
				}
			})
		}
	})
	t.Run("leave water", func(t *testing.T) {
		wet, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
		if err != nil {
			t.Fatal(err)
		}
		lake := Point{X: 5500, Y: 500}
		for _, tc := range []struct {
			name   string
			pos    Point
			dry    bool
			stood  time.Duration // StoodAt before now
			scroll bool
			want   ActionKind
		}{
			{name: "out of water", pos: Point{X: 3500, Y: 500}, dry: true, want: ActHold},
			{name: "a stand-up just settling holds the scroll", pos: lake, stood: time.Second, scroll: true, want: ActHold},
			{name: "a stand-up long past reads the scroll", pos: lake, stood: 2 * storeStandSettle, scroll: true, want: ActUseItem},
			{name: "no scroll asks /unstuck", pos: lake, want: ActUserCommand},
		} {
			t.Run(tc.name, func(t *testing.T) {
				b, _, _ := newRig(t, wet, tc.pos)
				now := at(time.Minute)
				dried := false
				b.walk.hooks.Dry = func() { dried = true }
				b.walk.hooks.StoodAt = func() time.Time { return now.Add(-tc.stood) }
				if tc.scroll {
					b.world.Apply(ItemList{Items: []Item{soeStack(1)}}, t0)
				}
				a, _ := b.walk.LeaveWater(now)
				if a.Kind() != tc.want || dried != tc.dry {
					t.Errorf("kind %v dry hook %v, want %v and %v", a.Kind(), dried, tc.want, tc.dry)
				}
			})
		}
	})
}

// TestWalkObserveTalkExpiry checks the answer entry's every-kind part: a talk
// click's wait ends talkWait after the click, on whatever event comes.
func TestWalkObserveTalkExpiry(t *testing.T) {
	for _, tc := range []struct {
		name    string
		after   time.Duration
		expired bool
	}{{"within the wait", talkWait, false}, {"past the wait", talkWait + time.Millisecond, true}} {
		t.Run(tc.name, func(t *testing.T) {
			b, _, _ := newRig(t, testNav(t), Point{})
			b.walk.Talking(Point{X: 100}, t0)
			b.walk.Observe(UserInfo{ObjectID: pcID}, t0.Add(tc.after))
			if got := b.walk.talkAt.IsZero(); got != tc.expired {
				t.Errorf("talk wait cleared %v, want %v", got, tc.expired)
			}
		})
	}
}

// TestWalkWithoutInputs checks the zero inputs: a walker with no navigation
// ends every walk unreachable with no packet, and a nil log and metrics are
// the discarding ones.
func TestWalkWithoutInputs(t *testing.T) {
	w := New(newTestWorld(t), &fakeClock{now: t0}, nil, (*botmetrics.Bot)(nil), nil, Hooks{})
	a, st := w.GoTo(Point{X: 1000}, 0, Place, t0)
	if a.Kind() != ActHold || st != Unreachable || w.Failed() != "unreachable: "+reasonNoNav {
		t.Errorf("kind %v status %v failed %q, want a hold and unreachable: no nav", a.Kind(), st, w.Failed())
	}
	w.Sent(escapeAction(), t0)
	w.Observe(TeleportToLocation{ObjectID: selfID}, t0)
	if _, ok := w.LeaveWater(t0); ok {
		t.Error("LeaveWater acted with no navigation")
	}
}

// TestWalkBeginDecision checks the walk wake's decision flag: it offers a
// time only after a decision called GoTo, and BeginDecision forgets the call.
func TestWalkBeginDecision(t *testing.T) {
	b, _, _ := newRig(t, testNav(t), Point{})
	if _, ok := b.walk.WakeAt(); ok {
		t.Fatal("a wake offered before any decision")
	}
	b.walk.GoTo(Point{X: 1000}, 0, Place, t0)
	if _, ok := b.walk.WakeAt(); !ok {
		t.Fatal("no wake after GoTo")
	}
	b.walk.BeginDecision()
	if _, ok := b.walk.WakeAt(); ok {
		t.Error("a wake offered after BeginDecision with no segment in flight")
	}
}
