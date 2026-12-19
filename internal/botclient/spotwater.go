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
	// The owner chose 0.36 for the first home-run measurement (#1306), for
	// the t21_24_096xx and t21_24_094xx spots of the owner's data; those
	// counted dry ground off their spawn band, which no monster stands on and
	// no bot reaches, and the measure now leaves it out (measureShore).
	DefaultSpotDryShare = 0.36
	// spotShareStep is the grid, in world units, a territory's ground is
	// sampled on (nav.Planner.GroundShare): four geodata cells.
	spotShareStep = 64
)

// DrySpots returns the spots a farmer can hold out of water (kept), how many
// it dropped, and how many of those kept have their centre in water (shore).
// A spot whose centre snaps to a wet cell (nav.Planner.WetAt) is kept only as
// a shore spot (measureShore, #1276), which the claim snaps to dry ground of its
// territory (Brain.snapSpot); any other is dropped (#275). A walk to a place
// in water ends unreachable, as the planner swims only after a leader, and a
// bot left in water drowns once its breath and then its HP run out
// (docs/navigation.md, "Swimming"): no farmer can hold such a spot, and
// dropping it up front spares every farmer the walk there and the search it
// costs. A spot whose centre has no geodata is kept, as the walker judges it.
// A shore spot needs at least dryShare of its territory's ground on its height
// band dry, and a dry cell of the band near its centre; callers pass a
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
			if !measureShore(&p, sp).kept(dryShare) {
				continue
			}
			shore++
		}
		kept = append(kept, *sp)
	}
	return kept, len(spots) - len(kept), shore
}

// shoreMeasure is what the shore test finds on a wet-centred spot's
// territory: whether dry ground of its spawn band lies within spotSnap of the
// centre, how much of its band's ground is dry and wet, and where its dry
// ground lies in height.
type shoreMeasure struct {
	// near is true when a dry walkable cell of the territory on the spawn
	// band lies within spotSnap of the centre, the cell the claim snaps to.
	near bool
	// nearAny is near for a cell at any height.
	nearAny bool
	// dry and wet count the territory's sample points, on a spotShareStep
	// grid, whose ground on the spawn band is dry walkable or in water.
	dry, wet int
	// dryLow and dryHigh bound the height of the territory's dry ground at
	// any height, valid when hasDry.
	dryLow, dryHigh int
	hasDry          bool
}

// share is the dry part of the territory's ground on the spawn band.
func (m shoreMeasure) share() float64 {
	if m.dry+m.wet == 0 {
		return 0
	}
	return float64(m.dry) / float64(m.dry+m.wet)
}

// kept reports whether the spot is a shore spot at dryShare: a dry cell near
// its centre and at least dryShare of its territory's ground dry.
func (m shoreMeasure) kept(dryShare float64) bool {
	return m.near && m.dry > 0 && float64(m.dry) >= dryShare*float64(m.dry+m.wet)
}

// measureShore measures the wet-centred spot sp. Only
// ground on the territory's height band counts: the server draws a spawn at
// the geodata height nearest the middle of the band and again when it lies
// outside it (shared model/spawn randomLocation), so a mountain top over the
// sea floor holds no monster and no bot that farms from it meets one, and
// the dry share of a territory counts it in neither part (#1306: the
// t21_24_094xx and t21_24_096xx counted dry ground 4000 over their band, in
// no SCC a bot walks to from the isle's landing). A spot without a territory
// polygon has no ground to weigh and measures nothing.
func measureShore(p *nav.Planner, sp *datapack.Spot) (m shoreMeasure) {
	t := sp.Territory
	if t == nil || len(t.Nodes) < 3 {
		return m
	}
	inside := func(x, y int) bool { return t.Contains(datapack.Point{X: int32(x), Y: int32(y)}) }
	centre := toLoc(Point{X: sp.Center.X, Y: sp.Center.Y, Z: sp.Z})
	_, m.nearAny = p.NearestWalkableFunc(centre, spotSnap, func(c nav.Cell) bool {
		return inside(engine.WorldX(c.X), engine.WorldY(c.Y))
	})
	_, m.near = p.NearestWalkableFunc(centre, spotSnap, func(c nav.Cell) bool {
		return int32(c.Z) >= t.MinZ && int32(c.Z) <= t.MaxZ && inside(engine.WorldX(c.X), engine.WorldY(c.Y))
	})
	if !m.nearAny {
		return m
	}
	x0, y0, x1, y1 := t.Nodes[0].X, t.Nodes[0].Y, t.Nodes[0].X, t.Nodes[0].Y
	for _, nd := range t.Nodes[1:] {
		x0, y0, x1, y1 = min(x0, nd.X), min(y0, nd.Y), max(x1, nd.X), max(y1, nd.Y)
	}
	m.dry, m.wet = p.GroundShare(int(x0), int(y0), int(x1), int(y1), int(t.MinZ), int(t.MaxZ), spotShareStep, inside)
	m.dryLow, m.dryHigh, m.hasDry = p.DryRange(int(x0), int(y0), int(x1), int(y1), int(sp.Z), spotShareStep, inside)
	return m
}

// ShoreVerdict is what Nav.ShoreVerdicts says of one wet-centred spot with
// dry ground near its centre.
type ShoreVerdict struct {
	Maker string
	// Kept is whether the registry keeps it as a shore spot.
	Kept bool
	// Share is the dry part of its territory's ground on the spawn band,
	// Dry and Wet the sample points it is made of.
	Share    float64
	Dry, Wet int
	// DryLow and DryHigh bound the height of its dry ground at any height,
	// MinZ and MaxZ are its spawn band.
	DryLow, DryHigh, MinZ, MaxZ int
	// HasDry is whether it has dry ground at all: DryLow and DryHigh of 0
	// are a height only then.
	HasDry bool
	// Reason is why it is dropped, empty when kept.
	Reason string
}

// ShoreVerdicts judges every wet-centred spot of spots that has a dry
// walkable cell of its territory within spotSnap of the centre, at any
// height, the spots the half-share rule and the first 0.36 measure kept
// or weighed (#1276, #1306): one verdict each, in spots' order, for the
// registry's start line to explain what it kept and what it dropped. A nil
// n has none.
func (n *Nav) ShoreVerdicts(spots []datapack.Spot, dryShare float64) []ShoreVerdict {
	if n == nil || n.Water == nil {
		return nil
	}
	p := nav.Planner{Engine: n.Engine, Water: n.Water, CollisionHeight: defaultCollisionHeight}
	var out []ShoreVerdict
	for i := range spots {
		sp := &spots[i]
		if !p.WetAt(toLoc(Point{X: sp.Center.X, Y: sp.Center.Y, Z: sp.Z})) {
			continue
		}
		m := measureShore(&p, sp)
		if !m.nearAny {
			continue
		}
		v := ShoreVerdict{Maker: sp.Maker, Kept: m.kept(dryShare), Share: m.share(), Dry: m.dry, Wet: m.wet, DryLow: m.dryLow, DryHigh: m.dryHigh, HasDry: m.hasDry, MinZ: int(sp.Territory.MinZ), MaxZ: int(sp.Territory.MaxZ)}
		switch {
		case v.Kept:
		case !m.near:
			v.Reason = "no dry ground on its height band within reach of its centre"
		default:
			v.Reason = "too little of its ground on its height band is dry"
		}
		out = append(out, v)
	}
	return out
}
