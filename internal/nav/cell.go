package nav

import (
	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang/shared/geo/engine"
	"github.com/fatal10110/acis_golang/shared/model/location"
)

// Cell is one node of the cell graph: a geodata cell and the layer whose
// floor is at Z. The floor height names the layer, so a Cell stays the same
// node whatever the layer's index in the block.
type Cell struct {
	X, Y int   // geodata coordinates
	Z    int16 // floor height of the layer
}

// World returns the cell's centre on its floor.
func (c Cell) World() location.Location {
	return location.Location{X: engine.WorldX(c.X), Y: engine.WorldY(c.Y), Z: int(c.Z)}
}

// Planner plans for one walker. It is a plain value: a walker builds its own
// with its speed and collision height, and the engine it reads is shared and
// safe for concurrent reads. A Planner is not safe for concurrent use only in
// the sense that its fields must not change while a query runs.
type Planner struct {
	// Engine is the geodata the planner reads.
	Engine *engine.Engine
	// Lmax is the longest step after the first, in world units: run speed ×
	// Emax, the longest gap between the server's position updates.
	// docs/navigation.md ("Settled by N0", Emax) measured 141 ms at most on
	// the live server; the walker (N5) supplies it with a margin.
	Lmax float64
	// CollisionHeight is the walker's collision height: a layer with another
	// layer less than twice that above it cannot be clicked to, because the
	// server lands the click on the upper one (docs/navigation.md, "Head-level
	// Z on multilayer").
	CollisionHeight float64
	// Budget caps the cells a route search expands, across its replans.
	Budget int
	// Expanded, when set, has added to it the cells every search of this
	// planner and its copies expands (the hierarchy's legs and walks back
	// among them): what a plan cost, counted rather than timed. The planner's
	// owner reads it between queries; nil counts nothing.
	Expanded *int
	// Water is the water zones routes keep out of; nil is none. A planner
	// for a hierarchy reads the Water its nav cache was built with.
	Water *Water
	// Swim is the longest stretch of water a route may swim, in world
	// units measured in 3D: the walker's swim speed times the breath it
	// allows one stretch. Zero keeps routes out of water. With a Swim the
	// cell search, the string pull and the step-chain check take swim moves
	// by the server's swim rules (docs/navigation.md, "Swimming");
	// Hierarchy.Route never swims.
	Swim float64
	// MaxSegment caps a segment's length in world units, below navSegment;
	// zero is navSegment. A walker toward a destination that moves keeps its
	// segments short: a segment in flight cannot be cut short (docs/walking.md,
	// "Follower and moving destinations"). Every route honors it: Route, the
	// swimming cell search, Hierarchy.Route and RouteOneWay.
	MaxSegment float64
	// Avoid is the columns the current route keeps out of; the zero value
	// is none. The cell search, the string pull and the refinement of
	// Hierarchy.Route honor it; its owner sets it per route.
	Avoid Avoid

	// noDrops refuses every drop (dropCost), for the hierarchy's endpoint
	// legs; set on a copy only.
	noDrops bool
	// covered is the extra cost of a step out of covered ground when
	// coveredSet, else DefaultCoveredCost: a hierarchy sets it on its
	// copies to what its nav cache was built with (withCovered), so the
	// zero Planner weighs covered ground as a default build does.
	covered    int32
	coveredSet bool
	// outdoor refuses every step out of covered ground, so a search never
	// passes under a roof, and costBound, when set, ends a search with
	// ErrUnreachable once its cheapest open cell costs at least that much:
	// the outdoor pass of a route between two outdoor ends (roundRoute).
	// outdoor needs a covered cost; set on a copy only.
	outdoor   bool
	costBound int32
}

// Locate snaps a world point to its cell and the layer nearest its Z, as the
// server's Height does. It reports false outside the world and on cells
// without geodata, which the planner treats as no-go.
func (p *Planner) Locate(at location.Location) (Cell, bool) {
	if engine.OutOfWorld(at.X, at.Y) || !p.Engine.HasGeo(at.X, at.Y) {
		return Cell{}, false
	}
	gx, gy := engine.GeoX(at.X), engine.GeoY(at.Y)
	return Cell{X: gx, Y: gy, Z: p.Engine.HeightNearest(gx, gy, at.Z)}, true
}

// WetAt reports whether the world point snaps to a wet cell: the cell and
// layer Locate gives it has its floor in one of the planner's water zones, as
// a walker standing there would be. A point Locate rejects is not wet.
func (p *Planner) WetAt(at location.Location) bool {
	c, ok := p.Locate(at)
	return ok && p.Water.wet(c.X, c.Y, c.Z)
}

// hasGeo reports whether the geodata cell belongs to a loaded non-null block.
// The null block answers open ground at height 0 to every query, so without
// this check a route would wander into unlisted regions.
func (p *Planner) hasGeo(gx, gy int) bool {
	return p.Engine.HasGeo(engine.WorldX(gx), engine.WorldY(gy))
}

// clickable reports whether a click with c's floor Z lands on c's layer: no
// other layer lies above it closer than twice the collision height.
func (p *Planner) clickable(c Cell, buf *[block.MaxLayers]block.Cell) bool {
	for _, l := range p.Engine.AppendLayers(buf[:0], c.X, c.Y) {
		if l.Height > c.Z && float64(l.Height-c.Z) < 2*p.CollisionHeight {
			return false
		}
	}
	return true
}

// coverClear is how far over a cell's floor another layer of its column may
// lie with the cell still in the open: more than a step's climb, less than a
// storey. It is the walker's open test (openClear in botclient, #617), so the
// ground the planner weighs as covered is the ground #640 measured as indoor.
const coverClear = 64

// DefaultCoveredCost is the extra cost, in tenths of a cell, of a step out of
// covered ground: a cell with a layer more than coverClear over its own, under
// a roof, an upper floor or a deck. A route then goes round a building rather
// than through it whenever the way round is less than
// DefaultCoveredCost/costCardinal times the covered stretch longer, and still
// enters where an end is inside (docs/navigation.md, "Covered ground"). It is
// a nav build parameter (BuildConfig.CoveredCost), recorded in the nav cache.
// It is maxCoveredCost, ten cells: routes avoid buildings as far as the
// weight takes them (#640, owner decision of 2026-11-30); 200 took 29 more
// of 5992 town routes round and doubled the long routes' cold p99.
const DefaultCoveredCost = 100

// coveredCost returns the extra cost of a step out of covered ground.
func (p *Planner) coveredCost() int32 {
	if p.coveredSet {
		return p.covered
	}
	return DefaultCoveredCost
}

// withCovered returns p weighing a step out of covered ground at cost.
func (p Planner) withCovered(cost int32) Planner {
	p.covered, p.coveredSet = cost, true
	return p
}

// CoveredCost returns the extra cost of a step out of covered ground p
// weighs, in tenths of a cell: DefaultCoveredCost for the zero Planner, the
// nav cache's for one from Hierarchy.Planner.
func (p *Planner) CoveredCost() int { return int(p.coveredCost()) }

// isCovered reports whether a layer of c's column lies more than coverClear
// over c's floor.
func (p *Planner) isCovered(c Cell, buf *[block.MaxLayers]block.Cell) bool {
	for _, l := range p.Engine.AppendLayers(buf[:0], c.X, c.Y) {
		if int(l.Height) > int(c.Z)+coverClear {
			return true
		}
	}
	return false
}

// coverExtra returns what a step out of c costs more for covered ground: 0
// in the open or when the planner weighs no covered ground.
func (p *Planner) coverExtra(c Cell, buf *[block.MaxLayers]block.Cell) int32 {
	if cost := p.coveredCost(); cost > 0 && p.isCovered(c, buf) {
		return cost
	}
	return 0
}

// direction is one cardinal step on the geodata grid.
type direction struct {
	dx, dy int
	flag   block.NSWE
}

// cardinals are the four crossings CanMove checks, with the NSWE bit the cell
// being left must allow (engine moveDirectionFor: +X is East, +Y is South).
var cardinals = [4]direction{
	{1, 0, block.East},
	{-1, 0, block.West},
	{0, 1, block.South},
	{0, -1, block.North},
}

// cross is the directed border crossing from c (whose layer has mask n) into
// the neighbour d, exactly as CanMove takes it: n must allow d, and the walker
// lands on the neighbour's layer nearest at or below c's floor plus
// block.CellIgnoreHeight. So a step goes down any height and up at most 48,
// and a step only where the step chain floors the next point on that landing
// (chainLands). Unless the planner swims, a crossing neither leaves nor enters a cell whose
// floor is in water. A swimmer's leg must pass the same CanMove (the swim
// branch of resolvePathLocked), so the floor graph is its graph too.
func (p *Planner) cross(c Cell, n block.NSWE, d direction) (Cell, block.NSWE, bool) {
	if !p.swims() && p.Water.wet(c.X, c.Y, c.Z) {
		return Cell{}, 0, false
	}
	return p.crossDry(c, n, d)
}

// crossDry is cross from a cell whose floor is known to be out of water, or
// a swimming planner's, so a caller crossing from one cell several times
// tests it once.
func (p *Planner) crossDry(c Cell, n block.NSWE, d direction) (Cell, block.NSWE, bool) {
	if !n.Allows(d.flag) {
		return Cell{}, 0, false
	}
	nx, ny := c.X+d.dx, c.Y+d.dy
	if !p.hasGeo(nx, ny) {
		return Cell{}, 0, false
	}
	h, nn, ok := p.Engine.NodeBelow(nx, ny, int(c.Z)+block.CellIgnoreHeight)
	if !ok || (!p.swims() && p.Water.wet(nx, ny, h)) || (p.noDrops && dropCost(c.Z, h) > 0) {
		return Cell{}, 0, false
	}
	if !p.chainLands(c, h, nx, ny) {
		return Cell{}, 0, false
	}
	return Cell{X: nx, Y: ny, Z: h}, nn, true
}

// chainLands reports whether the step chain walks the step from c down to the
// landing h of the cell (nx, ny): the chain floors its next point on the layer
// nearest the walker's Z plus 2*block.CellHeight (walk.Step), and CanMove
// takes the step only when that layer is the landing it walks to (its last
// check, landing == Height(target)). A layer over the ledge nearer to that
// height than the landing, a roof over the foot of a drop, refuses the drop
// for the chain whatever the cell search takes (#1397). So does a layer below
// the landing: with layers at Z and Z+40 the cell search lands on Z+40 (at or
// below Z+48) and the chain floors on Z (16 from Z+16, not 24), so a climb
// onto the close layer is refused too. A swimmer's step out of water is no
// ground step: the server moves it straight toward its target (swimStates),
// so nothing floors it.
func (p *Planner) chainLands(c Cell, h int16, nx, ny int) bool { // nx, ny: geodata cell
	if p.swims() && p.Water.wet(c.X, c.Y, c.Z) {
		return true
	}
	return p.Engine.HeightNearest(nx, ny, int(c.Z)+2*block.CellHeight) == h
}

// nswe returns the mask of c's own layer.
func (p *Planner) nswe(c Cell) block.NSWE {
	return p.Engine.NSWENearest(c.X, c.Y, int(c.Z))
}

// Step costs, in tenths of a cell: a cardinal step, a diagonal step, and the
// extra for leaving a cell next to a blocked edge or a drop. The clearance
// extra keeps routes off walls and ledges, which leaves a margin for the step
// chain and for dead reckoning (docs/navigation.md, "Wall clearance cost").
// A step out of covered ground costs coveredCost more (DefaultCoveredCost).
const (
	costCardinal  = 10
	costDiagonal  = 14
	costClearance = 10
)

// A drop is a step that lands more than dropBound below the cell it leaves:
// a fall off a wall or a cliff, past twice the climb limit, where a steep
// slope's steps stay within it. CanMove takes it (the server limits a
// descent by fall damage only), but a bot walking it looks like one jumping
// off a wall (#504). Each drop costs costDrop more per whole dropBound it
// falls (dropCost), in the cell search and in the nav build's edge costs, so
// a route goes down a ramp or through a gate whenever that way is less than
// costDrop/costCardinal cells longer per dropBound of the fall, and takes a
// drop only where no such way exists, as a one-way drop toward
// a leader below does (docs/navigation.md, "Drops"). A larger cost makes a
// leg that must drop flood more cells before it does. A swimming planner's
// step between two wet cells is no drop, however deep (Planner.fall).
const (
	dropBound = 2 * block.CellIgnoreHeight
	costDrop  = 1000
)

// dropCost returns costDrop for each whole dropBound a step from a floor at
// z down to one at to falls, when it is a drop, else 0: a fall's cost grows
// with its height, as its fall damage does (the server's FallDamageBase,
// the whole height times max HP over 1000 once the fall passes the safe
// fall height), so a high cliff weighs a longer way round than a ledge
// (#514).
func dropCost(z, to int16) int32 {
	if fall := int(z) - int(to); fall > dropBound {
		return costDrop * int32(fall/dropBound)
	}
	return 0
}

// fall is the drop cost of the step from c to to: dropCost, but none for a
// swimming planner's step between two wet cells. That step is a swim however
// deep it goes: the server skips its fall check for a swimmer (CheckFall with
// !liveSwimming), so a dive of the Seven Signs shafts, 2,200 units down, costs
// what a swim costs, not 22 cells of detour (#1318). A step out of the water's
// floor onto dry ground below still falls.
func (p *Planner) fall(c, to Cell) int32 {
	if p.swims() && p.Water.wet(c.X, c.Y, c.Z) && p.Water.wet(to.X, to.Y, to.Z) {
		return 0
	}
	return dropCost(c.Z, to.Z)
}

// neighbour is one directed edge out of a cell.
type neighbour struct {
	cell Cell
	cost int32
}

// neighbours appends every directed edge out of c to dst. Cardinal edges are
// the crossings CanMove allows. A diagonal edge needs both L-shaped detours
// open and landing on the same layer, and CanMove along the diagonal itself,
// as the server's pathfinder does for its corner steps
// (geo/pathfind/pathfind.go, cornerSteps and addCandidate).
//
// A swimming planner's edge into a wet cell costs swimCost times as much. An
// edge out of covered ground costs coveredCost more (DefaultCoveredCost).
func (p *Planner) neighbours(dst []neighbour, c Cell) []neighbour {
	swims := p.swims()
	if !swims && p.Water.wet(c.X, c.Y, c.Z) {
		return dst // no crossing leaves a cell in water
	}
	n := p.nswe(c)
	var next [4]Cell
	var nextNSWE [4]block.NSWE
	var open [4]bool
	edge := n != block.AllDirections
	for i, d := range cardinals {
		next[i], nextNSWE[i], open[i] = p.crossDry(c, n, d)
		if !open[i] {
			edge = true // a wall, a climb over 48 or no-go ground
			continue
		}
		if next[i].Z < c.Z-block.CellIgnoreHeight {
			edge = true // a drop
		}
	}
	var buf [block.MaxLayers]block.Cell
	extra := p.coverExtra(c, &buf)
	if p.outdoor && extra > 0 {
		return dst // an outdoor pass never leaves covered ground
	}
	if edge {
		extra += costClearance
	}
	fall := func(to Cell) int32 { return p.fall(c, to) }
	cost := func(c Cell, base int32) int32 {
		if swims && p.Water.wet(c.X, c.Y, c.Z) {
			return base * swimCost
		}
		return base
	}
	for i := range cardinals {
		if open[i] {
			dst = append(dst, neighbour{next[i], cost(next[i], costCardinal+extra) + fall(next[i])})
		}
	}
	// Diagonals: X index (East 0, West 1) then Y index (South 2, North 3).
	for _, xi := range [2]int{0, 1} {
		for _, yi := range [2]int{2, 3} {
			if !open[xi] || !open[yi] {
				continue
			}
			viaX, okX := p.crossFrom(next[xi], nextNSWE[xi], cardinals[yi])
			viaY, okY := p.crossFrom(next[yi], nextNSWE[yi], cardinals[xi])
			if !okX || !okY || viaX != viaY || (p.noDrops && dropCost(c.Z, viaX.Z) > 0) {
				continue
			}
			from, to := c.World(), viaX.World()
			if !p.Engine.CanMove(from.X, from.Y, from.Z, to.X, to.Y, to.Z) {
				continue
			}
			dst = append(dst, neighbour{viaX, cost(viaX, costDiagonal+extra) + fall(viaX)})
		}
	}
	return dst
}

// crossFrom is cross for the second leg of an L-shaped detour, from a cell
// the first leg landed on (so out of water, or a swimming planner's).
func (p *Planner) crossFrom(c Cell, n block.NSWE, d direction) (Cell, bool) {
	next, _, ok := p.crossDry(c, n, d)
	return next, ok
}
