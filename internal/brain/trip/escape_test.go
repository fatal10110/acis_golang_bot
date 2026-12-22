package trip

import (
	"testing"
	"time"

	actorplayer "github.com/fatal10110/acis_golang/shared/model/actor/player"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// originTile is the map tile of the world origin (tile 20;18).
var originTile = location.Point{X: 20, Y: 18}

// townsAt are gatekeepers, one town each, at the points ps; each lists one
// destination, as a gatekeeper the travel map keeps does.
func townsAt(ps ...Point) []gate {
	var gs []gate
	for i, p := range ps {
		gs = append(gs, gate{npc: int32(40000 + i), at: p, dests: []dest{{index: 0, at: Point{X: 1 << 20}, price: 1}}})
	}
	return gs
}

func locs(ps ...Point) []location.Location {
	var out []location.Location
	for _, p := range ps {
		out = append(out, location.Location{X: int(p.X), Y: int(p.Y), Z: int(p.Z)})
	}
	return out
}

// TestEscapeTown ports the present brain's TestEscapeTown: the restart point the
// server resolves at a position (restart.Table.CalculatedPoint), a restart
// area's for the race of the class played, else the map tile's, redirected for
// a banned base race; and the town nearest its places, the nearest town where
// there is none.
func TestEscapeTown(t *testing.T) {
	near, region, other := Point{}, Point{X: 50000}, Point{X: 100000}
	area, err := restart.NewArea([]location.Point{{X: 900, Y: 900}, {X: 1100, Y: 900}, {X: 1100, Y: 1100}, {X: 900, Y: 1100}}, -100, 100,
		map[actorplayer.Race]string{actorplayer.RaceHuman: "other"})
	if err != nil {
		t.Fatal(err)
	}
	table := &restart.Table{Areas: []restart.Area{area}, Points: []restart.Point{
		{
			Name: "region", MapRegions: []location.Point{originTile}, Points: locs(region),
			HasBannedRace: true, BannedRace: actorplayer.RaceDarkElf, BannedPoint: "other",
		},
		{Name: "other", Points: locs(other)},
	}}
	inArea := Point{X: 1000, Y: 1000}
	const humanFighter, darkFighter, orcFighter int32 = 0, 31, 44
	tests := []struct {
		name        string
		at          Point
		race, class int32
		karma       int32
		noTable     bool
		want        Point
	}{
		{name: "the region's point", at: Point{X: 10}, class: humanFighter, want: region},
		{name: "karma: the same point", at: Point{X: 10}, karma: 100, want: region},
		{name: "a banned base race", at: Point{X: 10}, race: 2, class: darkFighter, want: other},
		{name: "an area over the region", at: inArea, class: humanFighter, want: other},
		{name: "the area goes by the class played", at: inArea, class: orcFighter, want: near},
		{name: "above the area", at: Point{X: 1000, Y: 1000, Z: 500}, class: humanFighter, want: region},
		{name: "no region", at: Point{X: -100000}, want: near},
		{name: "no restart points", at: Point{X: 10}, noTable: true, want: near},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, 0)
			tbl := table
			if tt.noTable {
				tbl = nil
			}
			r.cfg.Travel = mapOf(tbl, townsAt(near, region, other)...)
			r.w.Self.Race, r.w.Self.ClassID, r.w.Self.Karma = tt.race, tt.class, tt.karma
			if got := r.take().EscapeTown(tt.at); got == nil || *got != tt.want {
				t.Errorf("EscapeTown(%v) = %v, want %v", tt.at, got, tt.want)
			}
		})
	}
	t.Run("no town", func(t *testing.T) {
		r := newRig(t, 0)
		r.cfg.Travel = mapOf(table)
		if got := r.take().EscapeTown(Point{X: 10}); got != nil {
			t.Errorf("EscapeTown with no town = %v, want none", got)
		}
	})
}

// TestLandingTown ports TestLandingTown: the town of a restart point whose places
// lie by two towns is the one by the most of them, the first on a tie.
func TestLandingTown(t *testing.T) {
	r := newRig(t, 0)
	r.cfg.Travel = mapOf(nil, townsAt(Point{}, Point{X: 50000})...)
	tr := r.take()
	tests := []struct {
		name   string
		places []location.Location
		want   *Point
	}{
		{name: "two of three by the second", places: locs(Point{X: 100}, Point{X: 49000}, Point{X: 51000}), want: &Point{X: 50000}},
		{name: "two of three by the first", places: locs(Point{X: 100}, Point{X: 200}, Point{X: 51000}), want: &Point{}},
		{name: "a tie goes to the first", places: locs(Point{X: 51000}, Point{X: 100}), want: &Point{X: 50000}},
		{name: "no place", places: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tr.landingTown(tt.places)
			if (got == nil) != (tt.want == nil) || got != nil && *got != *tt.want {
				t.Errorf("landingTown = %v, want %v", got, tt.want)
			}
		})
	}
	noTown := newRig(t, 0)
	noTown.cfg.Travel = mapOf(nil)
	if got := noTown.take().landingTown(locs(Point{})); got != nil {
		t.Errorf("landingTown with no town = %v, want none", got)
	}
}

// escapeRig is a bot at the origin whose Scroll of Escape lands it in the
// second town (the restart point of its map tile), the first being the nearest.
func escapeRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, 0)
	table := &restart.Table{Points: []restart.Point{{Name: "region", MapRegions: []location.Point{originTile}, Points: locs(Point{X: 50000})}}}
	r.cfg.Travel = mapOf(table, townsAt(Point{}, Point{X: 50000})...)
	r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{}}, t0)
	return r
}

// TestTripStartBothWays holds the town a supply trip starts from where the
// escape town and the nearest differ: a Scroll of Escape the bot does not walk
// away from lands it at the escape town, else it starts where it walks to.
func TestTripStartBothWays(t *testing.T) {
	escape, nearest := Point{X: 50000}, Point{}
	tests := []struct {
		name   string
		scroll bool
		walk   func() bool
		want   Point
	}{
		{name: "no scroll: the nearest town", want: nearest},
		{name: "a scroll: the escape town", scroll: true, want: escape},
		{name: "a scroll but a walking trip: the nearest town", scroll: true, walk: func() bool { return true }, want: nearest},
		{name: "a scroll, the trip not walking", scroll: true, walk: func() bool { return false }, want: escape},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := escapeRig(t)
			tr := r.take()
			tr.Hooks().SupplyWalk = tt.walk
			if tt.scroll {
				r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 5, TemplateID: scrollOfEscape, Count: 1}}}, t0)
			}
			if got := tr.TripStart(); got == nil || *got != tt.want {
				t.Errorf("TripStart = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestWalkInsteadPlansTheGoalAgain ports TestSaleTownFromLanding's walk: a trip
// that turns to walking plans its goal again, from the town it walks to, when
// that is not the town the scroll lands in; where they are one the goal stays.
func TestWalkInsteadPlansTheGoalAgain(t *testing.T) {
	tests := []struct {
		name      string
		escapeFar bool
		wantGoals int
	}{
		{name: "the scroll lands elsewhere", escapeFar: true, wantGoals: 1},
		{name: "the scroll lands in the nearest town", wantGoals: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := escapeRig(t)
			if !tt.escapeFar {
				r.cfg.Travel = mapOf(nil, townsAt(Point{}, Point{X: 50000})...)
			}
			tr := r.take()
			var walks, goals int
			var goal Point
			h := tr.Hooks()
			h.SupplyCause = func() Cause { return CauseSale }
			h.SaleTown = func(_ time.Time) Point { return Point{X: 7} }
			h.SetGoal = func(p Point) { goals++; goal = p }
			h.SetWalk = func() { walks++ }
			tr.WalkInstead(t0)
			if walks != 1 || goals != tt.wantGoals || tt.wantGoals > 0 && goal != (Point{X: 7}) {
				t.Errorf("walks %d, goals %d (%v), want 1 walk and %d goals", walks, goals, goal, tt.wantGoals)
			}
		})
	}
}
