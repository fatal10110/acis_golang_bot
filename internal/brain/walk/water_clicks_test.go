package walk

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestWaterClicks checks the clicks the server walks straight, an attack on
// a monster and a pick-up of an item, against the lake over open ground
// (#884): a click whose line ends in water, or swims longer than one breath
// on the way, never goes out (LineOpen, PickUpOpen); a line that swims less
// than a breath to the far shore goes out as before. What combat does with a
// click that stays in (a stand point, a blacklisted monster) is its own.
func TestWaterClicks(t *testing.T) {
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
	if err != nil {
		t.Fatal(err)
	}
	shore, near, lake, far := Point{X: 3500, Y: 500}, Point{X: 3700, Y: 500}, Point{X: 5500, Y: 500}, Point{X: 6500, Y: 500}
	edge, wade, deep := Point{X: 4950, Y: 500}, Point{X: 5200, Y: 500}, Point{X: 5700, Y: 500}
	for _, tc := range []struct {
		name string
		from Point
		at   Point
		swim int32
		// attack and pickUp are whether the click goes out.
		attack, pickUp bool
	}{
		{name: "dry", from: shore, at: near, swim: 50, attack: true, pickUp: true},
		{name: "in the lake", from: shore, at: lake, swim: 50},
		{name: "in the lake, cannot swim", from: shore, at: lake, swim: 0},
		{name: "across the lake within a breath", from: shore, at: far, swim: 50, attack: true},
		{name: "across the lake, cannot swim", from: shore, at: far, swim: 0},
		{name: "across the lake past a breath", from: shore, at: far, swim: 20},
		{name: "off the shore", from: edge, at: wade, swim: 50},
		{name: "off the shore, cannot swim", from: edge, at: wade, swim: 0},
		{name: "swimming, deeper in", from: lake, at: deep, swim: 50},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _, _ := newRig(t, n, tc.from)
			b.world.Self.SwimSpeed = tc.swim
			w := b.walk.size()
			if got := w.LineOpen(tc.from, tc.at); got != tc.attack {
				t.Errorf("LineOpen(%+v, %+v) = %v, want %v", tc.from, tc.at, got, tc.attack)
			}
			if got := w.PickUpOpen(tc.from, tc.at); got != tc.pickUp {
				t.Errorf("PickUpOpen(%+v, %+v) = %v, want %v", tc.from, tc.at, got, tc.pickUp)
			}
		})
	}
}

// TestWaterPickUpSeaFloor is the pick-up on a hierarchy built without the
// lake, so its floor is ground of the shore's SCC: the SCC rule lets the
// walk out there, as it does on the owner's data for a wet cell whose
// membership the hierarchy cannot tell, and only the water check keeps the
// bot from being walked onto an item in the lake, or across it past a
// breath (#884).
func TestWaterPickUpSeaFloor(t *testing.T) {
	dry, err := buildTestNav(geotest.Scenes(), navWindow(0, 0, 1, 0))
	if err != nil {
		t.Fatal(err)
	}
	n := &botclient.Nav{Engine: dry.Engine, Hier: dry.Hier, Water: nav.NewWater([]nav.WaterBox{swimLake})}
	shore := Point{X: 3500, Y: 500}
	for _, tc := range []struct {
		name string
		item Point
		swim int32
		want bool
	}{
		{"dry", Point{X: 3700, Y: 500}, 50, true},
		{"off the shore", Point{X: 5200, Y: 500}, 50, false},
		{"in the lake", Point{X: 5500, Y: 500}, 50, false},
		{"across within a breath", Point{X: 6500, Y: 500}, 50, true},
		{"across past a breath", Point{X: 6500, Y: 500}, 20, false},
		{"across, cannot swim", Point{X: 6500, Y: 500}, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _, _ := newRig(t, n, shore)
			b.world.Self.SwimSpeed = tc.swim
			if got := b.walk.size().PickUpOpen(shore, tc.item); got != tc.want {
				t.Errorf("PickUpOpen(%+v) = %v, want %v", tc.item, got, tc.want)
			}
		})
	}
}

// TestWaterChase is the second way in (#884): the attack went out on dry
// ground and the server chases the monster, which then steps into the lake
// or past a breath across it. ChaseWet tells the chase has gone wet from where
// the bot is now to where the monster stands; a monster still on dry ground is
// chased on.
func TestWaterChase(t *testing.T) {
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
	if err != nil {
		t.Fatal(err)
	}
	shore, near := Point{X: 3500, Y: 500}, Point{X: 3700, Y: 500}
	for _, tc := range []struct {
		name string
		to   Point
		swim int32
		wet  bool
	}{
		{name: "dry", to: near, swim: 50},
		{name: "into the lake", to: Point{X: 5500, Y: 500}, swim: 50, wet: true},
		{name: "off the shore", to: Point{X: 5200, Y: 500}, swim: 50, wet: true},
		{name: "across the lake past a breath", to: Point{X: 6500, Y: 500}, swim: 20, wet: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _, _ := newRig(t, n, shore)
			b.world.Self.SwimSpeed = tc.swim
			b.world.Apply(MoveToLocation{ObjectID: selfID, Origin: shore, Dest: Point{X: 3680, Y: 500}}, t0)
			now := t0.Add(100 * time.Millisecond)
			if !b.world.Self.Moving(now) {
				t.Fatal("bot not moving, want it chasing")
			}
			if got := b.walk.size().ChaseWet(b.world.Self.Position(now), tc.to); got != tc.wet {
				t.Errorf("ChaseWet to %+v = %v, want %v", tc.to, got, tc.wet)
			}
		})
	}
}

// TestWaterChaseStand is the chase ending in a walk to a dry stand point
// (#884): the monster stops just inside the lake, within melee reach of the
// shore. The stand point that skips every wet point (StandPointWhere's accept)
// lies on the shore side of the lake.
func TestWaterChaseStand(t *testing.T) {
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
	if err != nil {
		t.Fatal(err)
	}
	shore, wet := Point{X: 3500, Y: 500}, Point{X: 5010, Y: 500}
	b, _, _ := newRig(t, n, shore)
	b.world.Self.SwimSpeed = 50
	w := b.walk.size()
	dry := func(p Point) bool { return !n.Water.Contains(int(p.X), int(p.Y), int(p.Z)) }
	stand, ok := w.StandPointWhere(shore, wet, 100, nav.StandLine, 23, dry)
	if !ok || int(stand.X) >= swimLake.X1 {
		t.Fatalf("stand point %+v %v, want a dry one short of the lake at %d", stand, ok, swimLake.X1)
	}
}
