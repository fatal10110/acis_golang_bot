package botclient

import (
	"bytes"
	"log/slog"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestWalkerPinnedEscape: walks that keep ending blocked where the server
// holds the bot, every refused segment stopped at its start (the server's
// stop == start), end the walkPinnedWalks-th in /unstuck under the breaker,
// as on isolated ground: the home run's hz687 over the river under a deck
// swam out, blocked at step 0, for good (#972). A refusal stops the asks
// until a teleport; a landing clears the count. A walk whose blocked stops
// move the bot never asks: it replans around them as before. A bot the
// server holds above the water zone's top over a floor in water is walked
// as on ground: it asks /unstuck at once rather than swim out from the
// floor.
func TestWalkerPinnedEscape(t *testing.T) {
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
	if err != nil {
		t.Fatal(err)
	}
	shore, lake := Point{X: 3500, Y: 500}, Point{X: 5500, Y: 500}
	atStart := func(origin, _ Point) Point { return origin }
	along := func(origin, to Point) Point {
		// The server walks 40 units of the segment, then blocks.
		d := horizontal2(origin, to)
		if d <= 40*40 {
			return to
		}
		f := 40 / math.Sqrt(float64(d))
		return Point{X: origin.X + int32(f*float64(to.X-origin.X)), Y: origin.Y + int32(f*float64(to.Y-origin.Y)), Z: origin.Z}
	}
	petition := []Event{SystemMessage{ID: msgNoUnstuckPetition}}
	teleport := []Event{TeleportToLocation{ObjectID: selfID, Pos: Point{X: 3000, Y: 500}}}
	for _, tc := range []struct {
		name  string
		pos   Point
		stop  func(origin, to Point) Point
		moves int    // refused segments before the ask; -1: never asks
		why   string // the ask's INFO line names it
		after []Event
		// again: after the events, the next walk asks again (true) or
		// sends no /unstuck (false).
		again bool
	}{
		{"swim-out blocked at its start", lake, atStart, walkPinnedWalks * walkMaxBlocked, "walks end blocked where it stands", nil, true},
		{"refusal stops the asks", lake, atStart, walkPinnedWalks * walkMaxBlocked, "walks end blocked where it stands", petition, false},
		{"a landing clears the count", lake, atStart, walkPinnedWalks * walkMaxBlocked, "walks end blocked where it stands", teleport, false},
		{"blocked stops that move the bot replan", lake, along, -1, "", nil, false},
		{"held above the water zone", Point{X: lake.X, Y: lake.Y, Z: int32(swimLake.MaxZ) + 30}, atStart, 0, "held above the water", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _, _ := newNavBrain(t, n, Persona{}, tc.pos)
			var logged bytes.Buffer
			b.log = slog.New(slog.NewTextHandler(&logged, nil))
			b.world.Self.SwimSpeed = 50
			now, moves := t0, 0
			var a Action
			var st walkStatus
			for i := 0; ; i++ {
				if i > 80 {
					if tc.moves < 0 {
						return
					}
					t.Fatalf("no /unstuck after 80 decisions, %d segments", moves)
				}
				a, st = walkStep(t, b, shore, now)
				if a.kind == actUserCommand || st == walkArrived {
					break
				}
				switch {
				case st == walkUnreachable:
					if b.walk.reason != reasonBlocked {
						t.Fatalf("walk ended %q, want blocked", b.walk.reason)
					}
					now = now.Add(walkRetry)
					continue
				case a.kind != actMove:
					t.Fatalf("decision %d: kind %v status %v, want a move", i, a.kind, st)
				}
				moves++
				stop := tc.stop(moveOrigin(a.payload), moveTarget(a.payload))
				if err := b.handle([]Event{MoveToLocation{ObjectID: selfID, Origin: stop, Dest: stop}}, now); err != nil {
					t.Fatal(err)
				}
				now = now.Add(time.Second)
			}
			if tc.moves < 0 {
				if a.kind == actUserCommand {
					t.Fatalf("asked /unstuck after %d segments that moved the bot", moves)
				}
				return
			}
			if a.kind != actUserCommand || moves != tc.moves {
				t.Fatalf("kind %v after %d segments, want /unstuck after %d", a.kind, moves, tc.moves)
			}
			if !strings.Contains(logged.String(), "walk asks /unstuck") || !strings.Contains(logged.String(), tc.why) {
				t.Errorf("no INFO line naming %q:\n%s", tc.why, logged.String())
			}
			if err := b.handle(tc.after, now.Add(time.Second)); err != nil {
				t.Fatal(err)
			}
			// No recall: the walk asks again past escapeRetry, unless the
			// server refused it or the bot landed.
			later := now.Add(escapeRetry + walkRetry)
			for range 3 {
				a, _ = walkStep(t, b, shore, later)
				if a.kind == actUserCommand {
					break
				}
				later = later.Add(walkRetry)
			}
			if got := a.kind == actUserCommand; got != tc.again {
				t.Errorf("after %d events: asked again %v, want %v", len(tc.after), got, tc.again)
			}
		})
	}
}

// TestLeaveWater: a bot in water whose pick finds no landing in reach,
// with no spot within its travel of any shore, idled for good with no walk
// to ask /unstuck from (#971, hz950 in the open sea). Its status names the
// case, and it reads a Scroll of Escape when it carries one, then asks
// /unstuck under the breaker and the petition refusal, holding while each
// runs; a landing ends it.
func TestLeaveWater(t *testing.T) {
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
	if err != nil {
		t.Fatal(err)
	}
	lake := Point{X: 5500, Y: 500}
	teleport := TeleportToLocation{ObjectID: selfID, Pos: Point{X: 3000, Y: 500}}
	type step struct {
		at     time.Duration
		events []Event
		kind   actionKind // actHold: nothing sent
	}
	tests := []struct {
		name   string
		scroll bool
		steps  []step
	}{
		{"asks /unstuck under the breaker", false, []step{
			{0, nil, actUserCommand},
			{time.Second, nil, actHold},
			{escapeRetry, nil, actUserCommand},
			{2 * escapeRetry, nil, actUserCommand},
			{3 * escapeRetry, nil, actHold},
		}},
		{"refusal stops the asks", false, []step{
			{0, nil, actUserCommand},
			{time.Second, []Event{SystemMessage{ID: msgNoUnstuckPetition}}, actHold},
			{escapeRetry + time.Second, nil, actHold},
		}},
		{"scroll first, /unstuck after a read that took it nowhere", true, []step{
			{0, nil, actUseItem},
			{time.Second, nil, actHold},
			{escapeRetry, nil, actUserCommand},
			{2 * escapeRetry, nil, actUserCommand},
		}},
		{"a landing ends it", false, []step{
			{0, nil, actUserCommand},
			{time.Second, []Event{teleport}, actHold},
			{escapeRetry + time.Second, nil, actHold},
		}},
	}
	newBrain := func(t *testing.T) *Brain {
		p := DefaultPersona()
		p.IdleChance = 0
		p.Spots.MaxTravel, p.Spots.Wander = 800, 200
		b, _, _ := newNavBrain(t, n, p, lake)
		b.world.Self.Level, b.world.Self.SwimSpeed = 5, 50
		b.cfg.Spots = NewSpotRegistry([]datapack.Spot{testSpot("far", 60000, 500, 3, 6, 9)}, 1)
		return b
	}
	// The failing search spends the whole swimOutBudget: run it once, and
	// give each case's walker its result (walker.out) as a search from the
	// same point would.
	first := newBrain(t)
	if _, ok := first.ashore(mustLocate(t, first, lake)); ok || !first.walk.out.ok {
		t.Fatalf("ashore found a landing or kept no search (%v)", first.walk.out.ok)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newBrain(t)
			b.walk.out = first.walk.out
			var logged bytes.Buffer
			b.log = slog.New(slog.NewTextHandler(&logged, nil))
			b.cfg.log = b.log
			if tt.scroll {
				b.world.Apply(ItemList{Items: []Item{soeStack(1)}}, t0)
			}
			for i, s := range tt.steps {
				now := at(time.Second + s.at)
				if err := b.handle(s.events, now); err != nil {
					t.Fatal(err)
				}
				a, _ := b.ruleSpot(now)
				if a.kind != s.kind {
					t.Fatalf("step %d at %v: kind %v, want %v", i, s.at, a.kind, s.kind)
				}
				if a.kind != actHold {
					if ok, err := b.send(a, now); !ok || err != nil {
						t.Fatalf("send %v: sent %v, %v", a.kind, ok, err)
					}
				}
			}
			if b.spot.why != noSpotWater {
				t.Errorf("no spot reason %q, want %q", b.spot.why, noSpotWater)
			}
			if !strings.Contains(logged.String(), noSpotWater) || !strings.Contains(logged.String(), "in water, no landing in reach: ") {
				t.Errorf("log names no in-water case:\n%s", logged.String())
			}
			if o := b.walk.out; !o.ok || o.route != nil {
				t.Errorf("search kept %v route %v, want its failure kept", o.ok, o.route)
			}
		})
	}
}
