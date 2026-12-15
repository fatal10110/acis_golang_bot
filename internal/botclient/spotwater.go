package botclient

import (
	"github.com/fatal10110/acis_golang/shared/geo/engine"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

const (
	// DefaultSpotDryShare is the share of a wet-centred spot's territory
	// that must be dry walkable ground for the registry to keep it as a
	// shore spot (#1276, #1306), unless -spot-dry-share says otherwise. The
	// bot farms it from the dry part and never enters the water. Its
	// monsters spawn over the whole territory and swim, so with little of it
	// dry most of them stand where a melee bot cannot reach them
	// (walker.wetLine) and an archer among them shoots it from the water.
	// The owner chose 0.36 for the first home-run measurement (#1306): it
	// opens the t21_24_096xx and t21_24_094xx spots of the owner's data.
	DefaultSpotDryShare = 0.36
	// spotShareStep is the grid, in world units, a territory's ground is
	// sampled on (nav.Planner.GroundShare): four geodata cells.
	spotShareStep = 64
)

// DrySpots returns the spots a farmer can hold out of water (kept), how many
// it dropped, and how many of those kept have their centre in water (shore).
// A spot whose centre snaps to a wet cell (nav.Planner.WetAt) is kept only as
// a shore spot (shoreSpot, #1276), which the claim snaps to dry ground of its
// territory (Brain.snapSpot); any other is dropped (#275). A walk to a place
// in water ends unreachable, as the planner swims only after a leader, and a
// bot left in water drowns once its breath and then its HP run out
// (docs/navigation.md, "Swimming"): no farmer can hold such a spot, and
// dropping it up front spares every farmer the walk there and the search it
// costs. A spot whose centre has no geodata is kept, as the walker judges it.
// A shore spot needs at least dryShare of its territory dry; callers pass a
// share in (0, 1], DefaultSpotDryShare unless the operator chose one.
// A nil n drops none.
func (n *Nav) DrySpots(spots []datapack.Spot, dryShare float64) (kept []datapack.Spot, dropped, shore int) {
	if n == nil || n.Water == nil {
		return spots, 0, 0
	}
	// The claim's snapSpot judges walkable cells at the bot's height
	// (walker.go plan); the shore test must judge them the same way.
	p := nav.Planner{Engine: n.Engine, Water: n.Water, CollisionHeight: defaultCollisionHeight}
	kept = make([]datapack.Spot, 0, len(spots))
	for i := range spots {
		sp := &spots[i]
		if p.WetAt(toLoc(Point{X: sp.Center.X, Y: sp.Center.Y, Z: sp.Z})) {
			if !shoreSpot(&p, sp, dryShare) {
				continue
			}
			shore++
		}
		kept = append(kept, *sp)
	}
	return kept, len(spots) - len(kept), shore
}

// shoreSpot reports whether the wet-centred spot sp is a shore spot: a dry
// walkable cell of its territory lies within spotSnap of the centre, as the
// claim's snap needs, and at least dryShare of the territory is dry
// walkable ground. A spot without a territory polygon has no ground to weigh
// and is none.
func shoreSpot(p *nav.Planner, sp *datapack.Spot, dryShare float64) bool {
	t := sp.Territory
	if t == nil || len(t.Nodes) < 3 {
		return false
	}
	inside := func(x, y int) bool { return t.Contains(datapack.Point{X: int32(x), Y: int32(y)}) }
	centre := toLoc(Point{X: sp.Center.X, Y: sp.Center.Y, Z: sp.Z})
	if _, ok := p.NearestWalkableFunc(centre, spotSnap, func(c nav.Cell) bool {
		return inside(engine.WorldX(c.X), engine.WorldY(c.Y))
	}); !ok {
		return false
	}
	x0, y0, x1, y1 := t.Nodes[0].X, t.Nodes[0].Y, t.Nodes[0].X, t.Nodes[0].Y
	for _, nd := range t.Nodes[1:] {
		x0, y0, x1, y1 = min(x0, nd.X), min(y0, nd.Y), max(x1, nd.X), max(y1, nd.Y)
	}
	dry, wet := p.GroundShare(int(x0), int(y0), int(x1), int(y1), int(sp.Z), spotShareStep, inside)
	return dry > 0 && float64(dry) >= dryShare*float64(dry+wet)
}
