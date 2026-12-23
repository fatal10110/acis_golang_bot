package nav

import (
	"errors"
	"testing"

	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang/shared/geo/engine"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// The roofed drops of #1397, in region-local cells. The ledge scene is the
// Rune guild halls' in small: a plateau Wall high from column 90 on, the
// ground to its west, and over the ground's foot of the ledge (columns 80-89)
// a roof at ledgeRoof, 360 over the lip. The step chain floors the next point
// on the layer nearest the walker's Z + 16, the roof (344 from 416; the
// ground is 416 down), and CanMove then refuses the drop, though the layer
// at or below Z + 48, the ground, is there to land on.
//
// The stairs scene is the same refusal at a small scale and both ways: ground,
// then two steps of 40 up (columns 90-99 and 100 on; CanMove climbs less than
// block.CellIgnoreHeight), each lower column roofed 104 over its floor.
// Climbing lands on the step, going down floors on the roof (48 from Z + 16,
// the floor below 56 down), so the stairs go up and nothing goes down them.
const (
	ledgeRoof = 760
	stepZ     = 40
	roofOver  = 104
)

func ledgeTerrain(roof bool) *geotest.Terrain {
	t := (&geotest.Terrain{}).Raise(90, 0, 511, 511, geotest.Wall)
	if roof {
		t.AddDeck(80, 0, 89, 511, ledgeRoof)
	}
	return t
}

func stairsTerrain(roof bool) *geotest.Terrain {
	t := (&geotest.Terrain{}).Raise(90, 0, 99, 511, stepZ).Raise(100, 0, 511, 511, 2*stepZ)
	if roof {
		t.AddDeck(80, 0, 89, 511, roofOver).AddDeck(90, 0, 99, 511, stepZ+roofOver)
	}
	return t
}

// closeLayersTerrain is a floor with a second layer closeGap over it from
// column 90 on, on the same ground. A walker on the lower layer steps onto it
// from column 89 or along it: the cell search lands on the upper layer (the
// nearest at or below Z + 48), the chain floors on the lower one (16 from
// Z + 16, the upper 24), and CanMove refuses the step, the upper layer
// being no landing of the lower floor. No drop is involved: the refusal is a
// climb of closeGap (the review of #1428).
const closeGap = 40

func closeLayersTerrain() *geotest.Terrain {
	return (&geotest.Terrain{}).AddDeck(90, 0, 511, 511, closeGap)
}

// roofScene is one terrain, its engine and its hierarchy over the clusters of
// side 32 holding columns 32-159 and rows 32-159, with a point of the high
// ground and one of the low.
type roofScene struct {
	e         *engine.Engine
	th        *testHier
	high, low geotest.Point
}

func buildRoofScene(t *testing.T, terrain *geotest.Terrain, high geotest.Point) roofScene {
	t.Helper()
	e, err := buildEngine(terrain)
	if err != nil {
		t.Fatal(err)
	}
	return roofScene{e, buildHier(t, e, 32, nil, window(32, 1, 1, 4, 4)), high, geotest.Point{CellX: 60, CellY: 100, Z: geotest.Ground}}
}

// TestCrossDryFollowsTheChain pins #1397: a crossing the cell search and the
// nav build take is one the step chain walks. For each layer of each cell and
// each direction, crossDry takes the step exactly where CanMove passes it onto
// the layer the chain floors the next point on (Height at Z + 2*CellHeight).
// The scenes hold roofed and plain drops, roofed and plain stairs, and two
// layers 40 apart (a climb the chain refuses, no drop at all); the test fails
// if none of the refusing scenes is refused, so it cannot pass on scenes that
// do not layer anything.
func TestCrossDryFollowsTheChain(t *testing.T) {
	scenes := []struct {
		name    string
		terrain *geotest.Terrain
		refused bool
	}{
		{"plain ledge", ledgeTerrain(false), false},
		{"roofed ledge", ledgeTerrain(true), true},
		{"plain stairs", stairsTerrain(false), false},
		{"roofed stairs", stairsTerrain(true), true},
		{"close layers", closeLayersTerrain(), true},
	}
	for _, sc := range scenes {
		t.Run(sc.name, func(t *testing.T) {
			e, err := buildEngine(sc.terrain)
			if err != nil {
				t.Fatal(err)
			}
			p := &Planner{Engine: e, Lmax: testLmax, CollisionHeight: 23}
			ox, oy := regionOrigin()
			refused, taken := 0, 0
			var buf [block.MaxLayers]block.Cell
			for y := 60; y < 64; y++ {
				for x := 76; x < 110; x++ {
					for _, l := range e.AppendLayers(buf[:0], ox+x, oy+y) {
						c := Cell{X: ox + x, Y: oy + y, Z: l.Height}
						for _, d := range cardinals {
							to, _, ok := p.crossDry(c, p.nswe(c), d)
							nx, ny := c.X+d.dx, c.Y+d.dy
							nz := int(e.Height(engine.WorldX(nx), engine.WorldY(ny), int(c.Z)+2*block.CellHeight))
							chain := e.CanMove(engine.WorldX(c.X), engine.WorldY(c.Y), int(c.Z), engine.WorldX(nx), engine.WorldY(ny), nz)
							if ok != chain {
								t.Fatalf("%v by %+d%+d: crossDry %v (to %v), the chain %v (floor %d)", c, d.dx, d.dy, ok, to, chain, nz)
							}
							if h, _, below := e.NodeBelow(nx, ny, int(c.Z)+block.CellIgnoreHeight); ok {
								taken++
							} else if below && p.nswe(c).Allows(d.flag) && int(h) != nz {
								refused++ // a landing the cell search took before #1397
							}
						}
					}
				}
			}
			if taken == 0 || (refused > 0) != sc.refused {
				t.Errorf("%d crossings taken, %d refused by the floor rule alone; want refusals: %v", taken, refused, sc.refused)
			}
		})
	}
}

// roofBudget is a cell budget far under what a cell search over a scene's
// ground takes: a route that ends in it ends in ErrBudget, so a test wanting
// ErrUnreachable under it sees the hierarchy refuse the walk without a search.
const roofBudget = 1000

// members locates a and b in the scene's hierarchy.
func (sc roofScene) members(t *testing.T, a, b geotest.Point) (Member, Member) {
	t.Helper()
	ma, err := sc.th.h.Locate(pointCell(a), nil)
	if err != nil {
		t.Fatal(err)
	}
	mb, err := sc.th.h.Locate(pointCell(b), nil)
	if err != nil {
		t.Fatal(err)
	}
	return ma, mb
}

// TestRoofedLedgeHasNoRoute pins #1397: a drop off a ledge onto ground whose
// column holds a roof nearer the walker than the ground is a walk the step
// chain refuses, so the nav build joins nothing across it: the high ground
// does not reach the low, and the walk is ErrUnreachable at once, not a
// budget spent flooding the ground around. The plain ledge is the control: the
// high ground reaches the low one way, and the one-way route walks it.
func TestRoofedLedgeHasNoRoute(t *testing.T) {
	high := geotest.Point{CellX: 120, CellY: 100, Z: geotest.Wall}
	for _, roof := range []bool{false, true} {
		name := "plain ledge"
		if roof {
			name = "roofed ledge"
		}
		t.Run(name, func(t *testing.T) {
			sc := buildRoofScene(t, ledgeTerrain(roof), high)
			p := &Planner{Engine: sc.e, Lmax: testLmax, CollisionHeight: 23, Budget: roofBudget}
			mh, ml := sc.members(t, sc.high, sc.low)
			if mh.Kind() != InSCC || ml.Kind() != InSCC {
				t.Fatalf("kinds %v %v, want both in an SCC", mh.Kind(), ml.Kind())
			}
			h := sc.th.h
			if h.SameSCC(mh, ml) || h.Reachable(ml, mh) {
				t.Fatalf("SameSCC %v, low reaches high %v: nothing climbs the ledge", h.SameSCC(mh, ml), h.Reachable(ml, mh))
			}
			if got := h.Reachable(mh, ml); got == roof {
				t.Errorf("high reaches low: %v, want %v", got, !roof)
			}
			_, err := h.RouteOneWay(p, loc(sc.high), loc(sc.low), nil)
			switch {
			case roof && !errors.Is(err, ErrUnreachable):
				t.Errorf("one-way route over the roofed ledge: %v, want ErrUnreachable", err)
			case !roof && err != nil:
				t.Errorf("one-way route over the plain ledge: %v", err)
			}
			if _, err := h.Route(p, loc(sc.high), loc(sc.low), nil); !errors.Is(err, ErrUnreachable) {
				t.Errorf("route: %v, want ErrUnreachable", err)
			}
		})
	}
}

// TestRoofedStairsSplitTheSCC pins #1397 where the walk goes both ways: stairs
// of two steps, each lower column roofed, are climbed but not descended by
// the step chain, so the nav build keeps the low ground and the top in two
// SCCs, the low reaching the top one way, and a route over them is
// ErrUnreachable at once. The plain stairs are one SCC, which routes.
func TestRoofedStairsSplitTheSCC(t *testing.T) {
	high := geotest.Point{CellX: 120, CellY: 100, Z: 2 * stepZ}
	for _, roof := range []bool{false, true} {
		name := "plain stairs"
		if roof {
			name = "roofed stairs"
		}
		t.Run(name, func(t *testing.T) {
			sc := buildRoofScene(t, stairsTerrain(roof), high)
			p := &Planner{Engine: sc.e, Lmax: testLmax, CollisionHeight: 23, Budget: roofBudget}
			mh, ml := sc.members(t, sc.high, sc.low)
			h := sc.th.h
			if mh.Kind() != InSCC || ml.Kind() != InSCC {
				t.Fatalf("kinds %v %v, want both in an SCC", mh.Kind(), ml.Kind())
			}
			if same := h.SameSCC(mh, ml); same == roof {
				t.Fatalf("SameSCC %v, want %v", same, !roof)
			}
			if !h.Reachable(ml, mh) {
				t.Error("the low ground does not reach the top: climbing is no drop")
			}
			if got := h.Reachable(mh, ml); got == roof {
				t.Errorf("the top reaches the low ground: %v, want %v", got, !roof)
			}
			for _, way := range [][2]geotest.Point{{sc.high, sc.low}, {sc.low, sc.high}} {
				_, err := h.Route(p, loc(way[0]), loc(way[1]), nil)
				switch {
				case roof && !errors.Is(err, ErrUnreachable):
					t.Errorf("route %v to %v: %v, want ErrUnreachable at once", way[0], way[1], err)
				case !roof && err != nil:
					t.Errorf("route %v to %v: %v", way[0], way[1], err)
				}
			}
			big := &Planner{Engine: sc.e, Lmax: testLmax, CollisionHeight: 23, Budget: 1 << 20}
			if _, err := h.RouteOneWay(big, loc(sc.low), loc(sc.high), nil); err != nil {
				t.Errorf("one-way route up the stairs: %v", err)
			}
		})
	}
}
