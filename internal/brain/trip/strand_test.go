package trip

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// farSpot is a spot of the bot's level 20 by the second town (x 90000).
func farSpot() datapack.Spot {
	return datapack.Spot{Maker: "far", Center: datapack.Point{X: 90000}, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 10}
}

func TestFarmsNear(t *testing.T) {
	r := newRig(t, 5000)
	tr := r.take()
	if !tr.FarmsNear(Point{X: 2000}) {
		t.Error("with no spot registry every place farms")
	}
	r.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{farSpot()}, 1)
	tests := []struct {
		name  string
		at    Point
		level int32
		want  bool
	}{
		{name: "by the spot", at: Point{X: 90000}, level: 20, want: true},
		{name: "the first town, a spot far off", at: Point{X: 2000}, level: 20, want: false},
		{name: "the level changed: memo emptied, no spot fits", at: Point{X: 90000}, level: 40, want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r.w.Self.Level = tc.level
			if got := tr.FarmsNear(tc.at); got != tc.want {
				t.Errorf("FarmsNear = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestWayBack(t *testing.T) {
	r := newRig(t, 5000)
	r.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{farSpot()}, 1)
	tr := r.take()
	tests := []struct {
		name     string
		at       Point
		maxPrice int32
		fare     int64
		ok       bool
	}{
		{name: "where it farms: nothing kept", at: Point{X: 90000}, maxPrice: 50000, fare: 0, ok: true},
		{name: "the way back is the gatekeeper's fare", at: Point{X: 2000}, maxPrice: 50000, fare: 1000, ok: true},
		{name: "a fare over the persona's cap is no way", at: Point{X: 2000}, maxPrice: 900, fare: 0, ok: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r.p.Travel.MaxPrice = tc.maxPrice
			tr.strand = strandCache{}
			fare, ok := tr.WayBack(tc.at)
			if fare != tc.fare || ok != tc.ok {
				t.Errorf("WayBack = %d %v, want %d %v", fare, ok, tc.fare, tc.ok)
			}
			// The memo answers the same.
			if f2, ok2 := tr.WayBack(tc.at); f2 != fare || ok2 != ok {
				t.Errorf("memoized WayBack = %d %v", f2, ok2)
			}
		})
	}
}

func TestTownFare(t *testing.T) {
	r := newRig(t, 5000)
	tr := r.take()
	a, b := Point{X: 2000}, Point{X: 90000}
	if f, ok := tr.TownFare(a, b); f != 1000 || !ok {
		t.Errorf("TownFare a to b = %d %v, want 1000", f, ok)
	}
	if f, ok := tr.TownFare(b, a); f != 800 || !ok {
		t.Errorf("TownFare b to a = %d %v, want 800", f, ok)
	}
	if f, ok := tr.TownFare(a, a); f != 0 || !ok {
		t.Errorf("TownFare a to a = %d %v, want 0", f, ok)
	}
	if _, ok := tr.TownFare(a, Point{X: 40000}); ok {
		t.Error("a town the map lacks has a fare")
	}
}

func TestEscapeTownAndGoal(t *testing.T) {
	r := newRig(t, 5000)
	tr := r.take()
	here := Point{X: 2100}
	// The travel map holds no restart points: the scroll lands at the nearest
	// town, and TripStart is the nearest town without a scroll.
	if town := tr.EscapeTown(here); town == nil || *town != (Point{X: 2000}) {
		t.Errorf("EscapeTown = %v, want the nearest town", town)
	}
	if town := tr.TripStart(); town == nil || *town != (Point{X: 2000}) {
		t.Errorf("TripStart = %v, want the nearest town", town)
	}

	var goal Point
	var walks int
	h := tr.Hooks()
	h.SetGoal, h.SetWalk = func(p Point) { goal = p }, func() { walks++ }
	h.GearTown = func() Point { return Point{X: 1} }
	h.SaleTown = func(time.Time) Point { return Point{X: 2} }
	h.BuyTown = func(time.Time) Point { return Point{X: 3} }
	tests := []struct {
		cause Cause
		want  Point
	}{
		{CauseGear, Point{X: 1}},
		{CauseSale, Point{X: 2}},
		{CauseBuy, Point{X: 3}},
		{CauseNone, Point{}},
	}
	for _, tc := range tests {
		goal = Point{}
		h.SupplyCause = func() Cause { return tc.cause }
		tr.PlanGoal(t0)
		if goal != tc.want {
			t.Errorf("cause %d: goal %v, want %v", tc.cause, goal, tc.want)
		}
	}
	tr.WalkInstead(t0)
	if walks != 1 {
		t.Errorf("WalkInstead turned the trip into a walk %d times", walks)
	}

	// With a scroll in the bag and no walk, the trip starts at the escape town.
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 5, TemplateID: scrollOfEscape, Count: 1}}}, t0)
	h.SupplyWalk = func() bool { return true }
	if tr.TripStart() == nil {
		t.Error("TripStart with a walking trip found no town")
	}
}
