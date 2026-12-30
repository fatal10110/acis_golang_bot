package walk

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// The fixture of ground with no way (#1684): a wall parts the open ground, and
// its one gap is under the water zone strait, so no walk joins the two sides
// and a swim does. The specs' hooks give the west side a way out and the east
// side none.
var strait = nav.WaterBox{X1: 7700, Y1: 2000, X2: 8700, Y2: 5000, MinZ: -50, MaxZ: 50}

var (
	straitOnce sync.Once
	straitNav  *botclient.Nav
	straitErr  error
)

func straitTestNav(tb testing.TB) *botclient.Nav {
	tb.Helper()
	straitOnce.Do(func() {
		end := block.RegionBlocksY*block.CellsY - 1
		t := (&geotest.Terrain{}).Raise(512, 0, 515, 199, geotest.Wall).Raise(512, 240, 515, end, geotest.Wall)
		straitNav, straitErr = buildTestNavWater(t, navWindow(0, 0, 3, 1), nav.NewWater([]nav.WaterBox{strait}))
	})
	if straitErr != nil {
		tb.Fatal(straitErr)
	}
	return straitNav
}

var (
	// besideWater is dry ground with no way 100 units off the strait, inland
	// past the shore the way off searches, live the ground with a way.
	besideWater = Point{X: 8800, Y: 3500}
	inland      = Point{X: 10000, Y: 3500}
	live        = Point{X: 7500, Y: 3500}
)

func westOfWall(p NavPoint) bool { return p.At.X < 8192 }

// strandedRig is a walker at pos on the strait with the specs' verdicts.
func strandedRig(t *testing.T, pos Point) *rig {
	t.Helper()
	b, _, _ := newRig(t, straitTestNav(t), pos)
	b.walk.hooks.WayFrom, b.walk.hooks.GateFrom = westOfWall, westOfWall
	b.world.Self.SwimSpeed = 50
	return b
}

// leaveStep is one decision of the rule that takes the bot off cut off ground,
// its packet sent.
func leaveStep(t *testing.T, b *rig, now time.Time) (Action, bool) {
	t.Helper()
	a, ok := b.walk.LeaveGround(now)
	if a.Kind() != ActHold {
		if sent, err := b.send(a, now); !sent || err != nil {
			t.Fatalf("send %v at %v: sent %v, %v", a.Kind(), now.Sub(t0), sent, err)
		}
	}
	return a, ok
}

// cast is the server starting the bot's recall cast, skill its id.
func recallCast(skill int32, hit time.Duration) Event {
	return MagicSkillUse{CasterID: selfID, SkillID: skill, HitTime: hit}
}

// TestSpecRecallNowhere: a recall whose cast ran to its end with no teleport
// is asked no more from its map tile, neither /unstuck nor the Scroll of
// Escape, until the bot is teleported; a cast the server cut short or never
// started says nothing about the place.
func TestSpecRecallNowhere(t *testing.T) {
	ranOut := 6 * time.Minute
	tests := []struct {
		name   string
		scroll bool
		events []Event // after the ask
		then   func(t *testing.T, b *rig, at time.Time)
		asks   bool
	}{
		{name: "the cast ran out: no second ask", events: []Event{recallCast(unstuckSkill, 5*time.Minute)}},
		{name: "a read that ran out: no /unstuck either", scroll: true, events: []Event{recallCast(recallSkill, 20*time.Second)}},
		{name: "a cast cut short: asks again", events: []Event{recallCast(unstuckSkill, 5*time.Minute), botclient.MagicSkillCanceled{CasterID: selfID}}, asks: true},
		{name: "no cast started: asks again", asks: true},
		{name: "another skill's cast says nothing", events: []Event{recallCast(1011, 5*time.Minute)}, asks: true},
		{
			name: "a teleport since: asks again", events: []Event{recallCast(unstuckSkill, 5*time.Minute)}, asks: true,
			then: func(t *testing.T, b *rig, at time.Time) {
				leaveStep(t, b, at) // notes the place
				b.handle([]Event{TeleportToLocation{ObjectID: selfID, Pos: inland}}, at)
			},
		},
		{
			name: "another map tile: asks again", events: []Event{recallCast(unstuckSkill, 5*time.Minute)}, asks: true,
			then: func(t *testing.T, b *rig, at time.Time) {
				leaveStep(t, b, at)
				b.world.Apply(StopMove{ObjectID: selfID, Pos: Point{X: 40000, Y: 3500}}, at)
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := strandedRig(t, inland)
			if tc.scroll {
				b.world.Apply(ItemList{Items: []Item{soeStack(2)}}, t0)
			}
			want := ActUserCommand
			if tc.scroll {
				want = ActUseItem
			}
			if a, _ := leaveStep(t, b, t0); a.Kind() != want {
				t.Fatalf("first ask: %v, want %v", a.Kind(), want)
			}
			b.handle(tc.events, t0)
			now := t0.Add(ranOut)
			if tc.then != nil {
				tc.then(t, b, now)
				now = now.Add(escapeEvery)
			}
			a, ok := leaveStep(t, b, now)
			if asked := a.Kind() == ActUserCommand; asked != tc.asks {
				t.Fatalf("second decision: %v (%v), asks %v", a.Kind(), ok, tc.asks)
			}
			if tc.asks {
				return
			}
			// Nor later, nor for a walk that finds the bot pinned there.
			if a, ok := leaveStep(t, b, now.Add(time.Hour)); ok || a.Kind() != ActHold {
				t.Errorf("an hour on: %v %v, want nothing: ground inland has no way off", a.Kind(), ok)
			}
			b.walk.pinned.walks, b.walk.pinned.at = walkPinnedWalks, inland
			if a, st := b.walk.GoTo(live, 0, Place, now.Add(2*time.Hour)); a.Kind() == ActUserCommand || st != Unreachable {
				t.Errorf("a pinned walk: %v %v, want unreachable with no /unstuck", a.Kind(), st)
			}
		})
	}
}

// TestSpecRecallNowhereWalk: the walk's own /unstuck, asked on isolated or
// pinned ground, notes a cast that ran out as the rule's does.
func TestSpecRecallNowhereWalk(t *testing.T) {
	b := strandedRig(t, inland)
	b.walk.pinned.walks, b.walk.pinned.at = walkPinnedWalks, inland
	a, _ := b.walk.GoTo(live, 0, Place, t0)
	if a.Kind() != ActUserCommand {
		t.Fatalf("pinned walk: %v, want /unstuck", a.Kind())
	}
	b.send(a, t0)
	b.handle([]Event{recallCast(unstuckSkill, 5*time.Minute)}, t0)
	if a, st := b.walk.GoTo(live, 0, Place, t0.Add(6*time.Minute)); a.Kind() == ActUserCommand || st != Unreachable {
		t.Errorf("after the cast: %v %v, want unreachable with no second /unstuck", a.Kind(), st)
	}
}

// walkOff drives the walk off the ground until it ends, answering every
// segment as the server does, and returns the segments' ends. mid, when set,
// runs after the first segment. asked reports a recall asked on the way.
func walkOff(t *testing.T, b *rig, now time.Time, mid func(b *rig, now time.Time)) (ends []Point, asked bool) {
	t.Helper()
	for i := 0; i < 80; i++ {
		a, _ := leaveStep(t, b, now)
		if a.Kind() == ActUserCommand {
			return ends, true
		}
		if a.Kind() == ActMove {
			origin, to := moveOrigin(a.Payload()), moveTarget(a.Payload())
			if !b.nav.Engine.CanMove(int(origin.X), int(origin.Y), int(origin.Z), int(to.X), int(to.Y), int(to.Z)) {
				t.Fatalf("segment %v to %v fails CanMove", origin, to)
			}
			ends = append(ends, to)
			b.handle([]Event{segAnswer(origin, to)}, now)
			now = b.world.Self.Arrival().Add(time.Second)
			if mid != nil && len(ends) == 1 {
				mid(b, now)
			}
			continue
		}
		if !b.walk.Leaving() {
			return ends, false
		}
		now = now.Add(time.Second)
	}
	t.Fatalf("still leaving after 80 decisions, segments %v", ends)
	return nil, false
}

// TestSpecLeaveByWater: once a recall took the bot nowhere, it walks off the
// ground with no way by water to the ground with a way, where the stretch of
// water fits one breath; ground inland of the shores, a swim past a breath or
// no verdict of ground with a gatekeeper gives no walk. A replan under way, in
// the water too, keeps going.
func TestSpecLeaveByWater(t *testing.T) {
	foreign := func(b *rig, now time.Time) {
		// Another rule's click drops the route: the walk plans again from the
		// water, its swim speed now too slow for the stretch left.
		b.world.Self.SwimSpeed = 5
		var a Action
		a.SetKind(ActMove)
		a.SetPayload(moveAction(live, live).Payload())
		b.walk.Sent(a, now)
		b.world.Apply(StopMove{ObjectID: selfID, Pos: Point{X: 8400, Y: 3500}}, now)
	}
	lost := func(b *rig, now time.Time) {
		b.walk.hooks.GateFrom, b.walk.gates = func(NavPoint) bool { return false }, nil
		foreign(b, now)
	}
	// The way off crosses into another map tile, where no recall was tried: the
	// walk goes on and asks none.
	crossed := func(b *rig, _ time.Time) { b.walk.recalled.nowhere = [2]int{99, 99} }
	warped := func(b *rig, now time.Time) {
		b.handle([]Event{TeleportToLocation{ObjectID: selfID, Pos: live}}, now)
	}
	tests := []struct {
		name   string
		pos    Point
		swim   int32
		noGate bool
		mid    func(*rig, time.Time)
		// off: the walk lands; ends: it ends otherwise, after one segment;
		// asks: a recall goes out after it.
		off, ends, asks bool
	}{
		{name: "beside the water: off by it", pos: besideWater, swim: 50, off: true},
		{name: "a replan in the water goes on", pos: besideWater, swim: 50, mid: foreign, off: true},
		{name: "across a map tile border", pos: besideWater, swim: 50, mid: crossed, off: true},
		{name: "the way off lost under way ends the walk", pos: besideWater, swim: 50, mid: lost, ends: true},
		{name: "a teleport ends the walk", pos: besideWater, swim: 50, mid: warped, ends: true, asks: true},
		{name: "a swim past one breath", pos: besideWater, swim: 10},
		{name: "inland of the shores", pos: inland, swim: 50},
		{name: "no ground with a gatekeeper told", pos: besideWater, swim: 50, noGate: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := strandedRig(t, tc.pos)
			b.world.Self.SwimSpeed = tc.swim
			if tc.noGate {
				b.walk.hooks.GateFrom = nil
			}
			var logged bytes.Buffer
			b.walk.log = slog.New(slog.NewTextHandler(&logged, nil))
			leaveStep(t, b, t0)
			b.handle([]Event{recallCast(unstuckSkill, 5*time.Minute)}, t0)
			ends, asked := walkOff(t, b, t0.Add(6*time.Minute), tc.mid)
			if asked != tc.asks {
				t.Fatalf("a recall asked on the way off %v, want %v; segments %v", asked, tc.asks, ends)
			}
			if tc.ends {
				if len(ends) != 1 || b.walk.Leaving() {
					t.Fatalf("segments %v, leaving %v: want the walk ended after one", ends, b.walk.Leaving())
				}
				return
			}
			if !tc.off {
				if len(ends) != 0 {
					t.Fatalf("segments %v, want none", ends)
				}
				// A way off refused for its swim is logged once, however
				// often the rule asks.
				leaveStep(t, b, t0.Add(10*time.Minute))
				if n := strings.Count(logged.String(), "no way off this ground within a breath"); n != map[bool]int{true: 1}[tc.swim == 10] {
					t.Errorf("logged the refused swim %d times: %s", n, logged.String())
				}
				return
			}
			if len(ends) == 0 || !westOfWall(NavPoint{At: ends[len(ends)-1]}) {
				t.Fatalf("segments %v, want to end west of the wall", ends)
			}
			if b.walk.Leaving() || b.walk.Status() != Arrived {
				t.Errorf("leaving %v status %v, want arrived", b.walk.Leaving(), b.walk.Status())
			}
		})
	}
}

// TestSpecSwimStranded: a follow's swim never ends on dry ground with no way,
// from ground with one or from the water; ground the bot already stands on
// takes it, and a swim out of water lands on ground with a way instead.
func TestSpecSwimStranded(t *testing.T) {
	shoreWater := Point{X: 8500, Y: 3500}
	tests := []struct {
		name     string
		from, to Point
		verdict  func(NavPoint) bool
		// west: the first click ends west of the wall; else it goes east.
		moves, west bool
	}{
		{name: "from ground with a way: refused", from: live, to: besideWater, verdict: westOfWall},
		{name: "no verdicts: it swims", from: live, to: besideWater, moves: true},
		{name: "from ground with none: it swims", from: live, to: besideWater, verdict: func(NavPoint) bool { return false }, moves: true},
		{name: "to a leader in the water: it swims", from: live, to: Point{X: 8200, Y: 3500}, verdict: westOfWall, moves: true},
		{name: "from the water: out to ground with a way", from: shoreWater, to: besideWater, verdict: westOfWall, moves: true, west: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := strandedRig(t, tc.from)
			b.walk.hooks.WayFrom, b.walk.hooks.GateFrom = tc.verdict, tc.verdict
			a, st := b.walk.GoTo(tc.to, 0, Follow, t0)
			if !tc.moves {
				if a.Kind() != ActHold || st != Unreachable {
					t.Fatalf("%v %v, want unreachable and no packet", a.Kind(), st)
				}
				return
			}
			if a.Kind() != ActMove {
				t.Fatalf("%v %v (%s), want a move", a.Kind(), st, b.walk.reason)
			}
			if to := moveTarget(a.Payload()); westOfWall(NavPoint{At: to}) != tc.west && tc.from == shoreWater {
				t.Errorf("first click %v, west %v", to, tc.west)
			}
		})
	}
}

// TestSpecSwimOutLandsWithAWay: the landing a swim out of water takes is never
// ground with no way, wherever the walk's destination lies.
func TestSpecSwimOutLandsWithAWay(t *testing.T) {
	for _, tc := range []struct {
		name string
		dest Point
	}{
		{"a destination in the water", Point{X: 8200, Y: 3500}},
		{"a destination off the geodata", Point{X: -200000, Y: -200000}},
		{"a destination on dry ground with no way", besideWater},
		{"a destination on dry ground with one", live},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := strandedRig(t, Point{X: 8000, Y: 3500})
			b.walk.dest = tc.dest
			lands := b.walk.landsFor()
			west, ok1 := b.walk.Locate(live)
			east, ok2 := b.walk.Locate(besideWater)
			if !ok1 || !ok2 {
				t.Fatal("shores off the navigation")
			}
			if lands(east) {
				t.Error("takes the landing with no way")
			}
			if tc.dest != besideWater && !lands(west) {
				t.Error("refuses the landing with a way")
			}
		})
	}
}

// TestSpecDropStranded: a follow takes no one way drop onto ground with no
// way, neither off ground in no abstract SCC (Walker.drop, the way into the
// basin of #1684) nor toward a leader down there (Walker.target).
func TestSpecDropStranded(t *testing.T) {
	none := func(NavPoint) bool { return false }
	t.Run("off one way ground", func(t *testing.T) {
		n := testNav(t)
		from := scenePoint(geotest.BridgeWestDeck, 0, 0)
		b, _, _ := newRig(t, n, from)
		c, ok := b.walk.plan.Locate(toLoc(from))
		if !ok {
			t.Fatal("off the geodata")
		}
		cur, err := n.Hier.Locate(c, nil)
		if err != nil {
			t.Fatal(err)
		}
		b.walk.plan.Budget = 0
		b.walk.hooks.WayFrom = none
		if _, err := b.walk.drop(toLoc(from), cur); !errors.Is(err, nav.ErrUnreachable) {
			t.Fatalf("drop onto ground with no way: %v, want ErrUnreachable", err)
		}
	})
	n := farDropTestNav(t)
	high, low := scenePoint(geotest.FarDropHigh, 0, 0), scenePoint(geotest.FarDropLow, 0, 0)
	for _, tc := range []struct {
		name  string
		way   func(NavPoint) bool
		moves bool
	}{
		{"toward a leader on ground with a way", func(NavPoint) bool { return true }, true},
		{"toward a leader on ground with none", func(p NavPoint) bool { return p.At.Z != low.Z }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _, _ := newRig(t, n, high)
			b.walk.plan.Budget = farDropBudget
			b.walk.hooks.WayFrom = tc.way
			a, st := b.walk.GoTo(low, 0, Follow, t0)
			if moved := a.Kind() == ActMove; moved != tc.moves {
				t.Fatalf("%v %v (%s), moves %v", a.Kind(), st, b.walk.reason, tc.moves)
			}
		})
	}
}

// TestSpecSearchesKeptApart: the search for the way off does not drop what a
// swim out search from the same point found, so neither runs again each plan.
func TestSpecSearchesKeptApart(t *testing.T) {
	b := strandedRig(t, Point{X: 8000, Y: 3500})
	b.walk.size()
	from := toLoc(Point{X: 8000, Y: 3500})
	asked := 0
	none := func(NavPoint) bool { asked++; return false }
	if _, ok := b.walk.SwimOut(from, SwimFor{}, none); ok || asked == 0 {
		t.Fatalf("first search: found %v after %d landings", ok, asked)
	}
	if _, ok := b.walk.wayOff(from); !ok {
		t.Fatal("no way off from the water")
	}
	asked = 0
	if _, ok := b.walk.SwimOut(from, SwimFor{}, none); ok || asked != 0 {
		t.Errorf("searched again: %d landings asked", asked)
	}
}

// TestSpecLeaveUnanswered: a walk off the server answers nothing of ends
// unreachable, and is not started again before walkRetry.
func TestSpecLeaveUnanswered(t *testing.T) {
	b := strandedRig(t, besideWater)
	var logged bytes.Buffer
	b.walk.log = slog.New(slog.NewTextHandler(&logged, nil))
	leaveStep(t, b, t0)
	b.handle([]Event{recallCast(unstuckSkill, 5*time.Minute)}, t0)
	now := t0.Add(6 * time.Minute)
	for i := 0; ; i++ {
		if i > 10 {
			t.Fatal("the walk off never ended")
		}
		leaveStep(t, b, now)
		if !b.walk.Leaving() {
			break
		}
		now = now.Add(walkAnswerWait + time.Second)
	}
	for range 3 {
		now = now.Add(time.Second)
		if a, ok := leaveStep(t, b, now); ok || a.Kind() != ActHold {
			t.Fatalf("at once after it ended: %v %v, want nothing", a.Kind(), ok)
		}
	}
	if n := strings.Count(logged.String(), "leaving by water"); n != 1 {
		t.Errorf("the walk off started %d times: %s", n, logged.String())
	}
	if a, ok := leaveStep(t, b, now.Add(walkRetry)); !ok || a.Kind() != ActMove {
		t.Errorf("after walkRetry: %v %v, want the walk off again", a.Kind(), ok)
	}
}
