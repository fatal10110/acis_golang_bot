package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// rect is the territory of the rectangle from (x0, y0) to (x1, y1).
func rect(x0, y0, x1, y1 int32) *datapack.Territory {
	return &datapack.Territory{Nodes: []datapack.Point{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}}
}

// square is a territory of side 2*half centred on (x, y).
func square(x, y, half int32) *datapack.Territory { return rect(x-half, y-half, x+half, y+half) }

// across is a territory every walk from farFrom to the far spot crosses.
var across = rect(3000, -1000, 4000, 7000)

// aggroSpot is a spot of aggressive level-lvl monsters seeing rng far over
// territory t.
func aggroSpot(name string, t *datapack.Territory, lvl, rng int) datapack.Spot {
	s := testSpot(name, t.Nodes[0].X, t.Nodes[0].Y, lvl, lvl, 9)
	s.Territory, s.AggroLevel, s.Aggressive, s.AggroRange = t, lvl, 9, rng
	return s
}

// farFrom is where the far walk tests' bot stands: off the split
// navigation's north edge, which the hierarchy routes from no cell of.
var farFrom = Point{X: 500, Y: 500}

// TestClaimFar checks the far walk (#915): a level 5 solo bot at farFrom
// with no spot of its level within Wander (3000), no trip and no fallback
// claims the spot of its level 6000 east only when the walker's route there
// passes no aggressive spot whose monsters outlevel it past the fit's
// margin (level 5 + Below 2): an aggressive level 19 spot across the way
// keeps it in place with the reason shown, one at level 7 or one off the
// way does not; a spot past FarWalk is not walked to.
func TestClaimFar(t *testing.T) {
	far := testSpot("far", 6500, 500, 4, 6, 9)
	// Level 7 aggressive monsters are within the fit's margin of a level 5
	// bot; the level 8 among them keep the spot itself from fitting it.
	aggro7 := aggroSpot("wolves", across, 7, 300)
	aggro7.MaxLevel = 8
	tests := []struct {
		name    string
		spots   []datapack.Spot
		farWalk int32
		claim   bool
		why     string
	}{
		{name: "nothing on the way", spots: []datapack.Spot{far}, farWalk: 10000, claim: true},
		{name: "aggressive level 19 across the way", spots: []datapack.Spot{far, aggroSpot("wolves", across, 19, 300)}, farWalk: 10000, why: noSpotRoute},
		{name: "aggressive level 7 across the way", spots: []datapack.Spot{far, aggro7}, farWalk: 10000, claim: true},
		{name: "aggressive level 19 off the way", spots: []datapack.Spot{far, aggroSpot("wolves", rect(3000, 7000, 4000, 8000), 19, 300)}, farWalk: 10000, claim: true},
		{name: "past FarWalk", spots: []datapack.Spot{far}, farWalk: 5000, why: noSpotNone},
		{name: "no far walk", spots: []datapack.Spot{far}, why: noSpotNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newSpotBrain(t, 5, tt.spots...)
			b.world.Self.move = StopAt(farFrom)
			nearPolicy(b)
			b.persona.Spots.FarWalk = tt.farWalk
			b.spot.tiered = true // a lower trip's mark, to be cleared by a spot of the bot's level
			b.ruleSpot(at(time.Second))
			if tt.claim && b.spot.tiered {
				t.Error("tiered still set after a far walk to a spot of the bot's level")
			}
			if b.spot.held != tt.claim || tt.claim && (b.spot.idx != 0 || Dist2D(b.spot.at, Point{X: 6500, Y: 500}) > spotSnap) {
				t.Fatalf("held %v idx %d at %+v, want claim %v of the far spot", b.spot.held, b.spot.idx, b.spot.at, tt.claim)
			}
			if why := b.spotWhy(); why != tt.why {
				t.Fatalf("spotWhy = %q, want %q", why, tt.why)
			}
		})
	}
}

// TestClaimFarOnce checks that the far walk plans each route once (#915):
// the next picks read the verdict kept for where the bot stands and its
// level, so an aggressive spot gone since does not change it; a level up
// plans the route again.
func TestClaimFarOnce(t *testing.T) {
	b := newSpotBrain(t, 5, testSpot("far", 6500, 500, 4, 7, 9), aggroSpot("wolves", across, 19, 300))
	b.world.Self.move = StopAt(farFrom)
	nearPolicy(b)
	b.persona.Spots.FarWalk = 10000
	b.ruleSpot(at(time.Second))
	if b.spot.held || len(b.spot.far) != 1 {
		t.Fatalf("held %v verdicts %d: want none held, one verdict", b.spot.held, len(b.spot.far))
	}
	b.cfg.Spots.spots[1].AggroLevel = 0
	b.ruleSpot(at(time.Second + spotRetry))
	if b.spot.held || b.spotWhy() != noSpotRoute {
		t.Fatalf("held %v why %q: want the kept verdict", b.spot.held, b.spotWhy())
	}
	b.world.Self.Level = 6
	b.ruleSpot(at(time.Second + 2*spotRetry))
	if !b.spot.held {
		t.Fatalf("level 6: held %v why %q, want the route planned again and the spot claimed", b.spot.held, b.spotWhy())
	}
}

// TestLegNear checks the leg test routeSafe reads: a leg through the
// territory, one crossing an edge with both ends outside, one passing
// within the range and one beyond it.
func TestLegNear(t *testing.T) {
	sq := square(0, 0, 100)
	tests := []struct {
		name string
		a, b Point
		rng  float64
		want bool
	}{
		{name: "an end inside", a: Point{}, b: Point{X: 1000}, want: true},
		{name: "across, ends outside", a: Point{X: -1000, Y: 50}, b: Point{X: 1000, Y: -50}, want: true},
		{name: "within range", a: Point{X: -1000, Y: 250}, b: Point{X: 1000, Y: 250}, rng: 200, want: true},
		{name: "beyond range", a: Point{X: -1000, Y: 350}, b: Point{X: 1000, Y: 350}, rng: 200},
		{name: "short of it along the axis", a: Point{X: -1000}, b: Point{X: -400}, rng: 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := legNear(sq, tt.a, tt.b, tt.rng); got != tt.want {
				t.Fatalf("legNear = %v, want %v", got, tt.want)
			}
		})
	}
}
