package nav

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/block"
	"github.com/fatal10110/acis_golang_bot/internal/geo/location"
)

// roundCost is the covered cost of the way-round probe: fifty cells per step
// out of covered ground, so its cell search leaves a building only where no
// way round exists within its budget.
const roundCost = 500

// roundBudget caps the cells the way-round probe expands per route.
const roundBudget = 1 << 21

// throughRun is the shortest stretch of a route under a roof, in 16-unit
// points, that TestOwnerTownsCovered counts as walking through a building:
// 128 units. Shorter stretches pass under eaves, arches and awnings.
const throughRun = 8

// townCovered is what TestOwnerTownsCovered measures around one town point.
type townCovered struct {
	routes, failed, indoor, points int
	// roofed counts the routes with any point under a roof, eaves those of
	// them under one for less than throughRun points at a time; cell counts the routes through a building the cell
	// planner, without the hierarchy, also takes through one.
	roofed, eaves, cell int
	// avoidable counts the routes under a roof whose way round the probe
	// found; round sums their way round's length over their route's.
	avoidable int
	round     float64
	// unknown counts the routes under a roof the probe ran out of budget on.
	unknown       int
	length, lines float64
	times         []time.Duration
	under         []string
}

// TestOwnerTownsCovered is the offline check of #640 in every town of the
// home run (gatekeeperTowns, the points TravelMap.Towns walks from). From
// open ground next to each town point it routes to the open ground on a
// 200-unit grid within 2500, as TestOwnerOrcCovered does in the Orc village,
// and logs per town the routes that run under a roof and their points there,
// the routes' length against the straight lines, the failures and the route
// times. Every route under a roof is checked against a way-round probe: a
// cell search weighing a step out of covered ground at roundCost. A route
// whose probe stays in the open passes through a building it could have
// gone round (avoidable, with the way round's length over the route's); one
// whose probe enters too has no way round. It runs on the owner's data only
// (ownerNav's variables, and BOT_NAV_DATAPACK for the towns); run it against
// nav caches built with different -covered costs to compare
// (docs/navigation.md, "Covered ground"). It fails when a town point has no
// open ground of its SCC nearby or no route at all.
func TestOwnerTownsCovered(t *testing.T) {
	xmlDir := os.Getenv("BOT_NAV_DATAPACK")
	if xmlDir == "" {
		t.Skip("BOT_NAV_DATAPACK not set: the owner-geodata probe runs locally only")
	}
	e, g, w := ownerNav(t)
	dp, err := datapack.Load(xmlDir)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHierarchy(g, e, w, 1<<30)
	p := &Planner{Engine: e, Lmax: testLmax, CollisionHeight: 23, Budget: 400000, Water: w}
	ps, probe := p.withCovered(g.covered), p.withCovered(roundCost)
	t.Logf("nav cache covered cost %d", g.CoveredCost())
	s := getScratch()
	defer putScratch(s)
	var buf [block.MaxLayers]block.Cell
	var all townCovered
	for _, town := range gatekeeperTowns(dp) {
		tc, ok := p.Locate(town.at)
		if !ok {
			t.Errorf("town %s %v is not walkable", town.name, town.at)
			continue
		}
		m, err := h.Locate(tc, nil)
		if err != nil {
			t.Errorf("town %s %v: %v", town.name, town.at, err)
			continue
		}
		start, ok := nearestOpen(t, h, &ps, town.at, m, 24)
		if !ok {
			// The Dark Elven village lies in a cave: every cell of it
			// is covered ground.
			t.Logf("town %s %v: no open ground of its SCC within 24 cells, skipped", town.name, town.at)
			continue
		}
		sc, _ := p.Locate(start)
		var tw townCovered
		for dy := -2400; dy <= 2400; dy += 200 {
			for dx := -2400; dx <= 2400; dx += 200 {
				if math.Hypot(float64(dx), float64(dy)) > 2500 {
					continue
				}
				to := location.Location{X: start.X + dx, Y: start.Y + dy, Z: start.Z}
				c, ok := p.Locate(to)
				if !ok || ps.isCovered(c, &buf) || !p.clickable(c, &buf) || p.Water.wet(c.X, c.Y, c.Z) {
					continue
				}
				if cm, err := h.Locate(c, nil); err != nil || !h.SameSCC(cm, m) {
					continue
				}
				to.Z = int(c.Z)
				began := time.Now()
				r, err := h.Route(p, start, to, nil)
				took := time.Since(began)
				if err != nil {
					tw.failed++
					t.Logf("town %s %+d%+d: %v", town.name, dx, dy, err)
					continue
				}
				tw.routes++
				tw.times = append(tw.times, took)
				l := routeLength(r)
				tw.length += l
				tw.lines += segLen(start, to)
				n, run := coveredRun(&ps, r)
				if n > 0 {
					tw.roofed++
				}
				if run < throughRun {
					if n > 0 {
						tw.eaves++
					}
					continue
				}
				tw.indoor++
				tw.points += n
				mark := ""
				if cr, err := ps.Route(start, to); err != nil {
					mark = " cell " + err.Error()
				} else if _, run := coveredRun(&ps, cr); run >= throughRun {
					tw.cell++
					mark = " cell"
				}
				switch cells, _, err := probe.search(s, sc, c, roundBudget, nil, anywhere); {
				case errors.Is(err, ErrBudget):
					tw.unknown++
					mark = " budget"
				case err != nil:
					t.Errorf("town %s %+d%+d: way-round probe: %v", town.name, dx, dy, err)
				case cellsRun(&ps, cells) == 0:
					round := cellsLength(cells) / l
					tw.avoidable++
					tw.round += round
					mark += fmt.Sprintf(" round %.2fx", round)
				}
				tw.under = append(tw.under, fmt.Sprintf("%+d%+d:%d%s", dx, dy, n, mark))
			}
		}
		if tw.routes == 0 {
			t.Errorf("town %s %v: no route to open ground", town.name, start)
			continue
		}
		t.Logf("town %s %v: %s", town.name, start, tw.summary())
		if len(tw.under) > 0 {
			t.Logf("town %s through a building (offset: covered points): %s", town.name, strings.Join(tw.under, " "))
		}
		all.routes += tw.routes
		all.failed += tw.failed
		all.indoor += tw.indoor
		all.roofed += tw.roofed
		all.eaves += tw.eaves
		all.cell += tw.cell
		all.points += tw.points
		all.avoidable += tw.avoidable
		all.round += tw.round
		all.unknown += tw.unknown
		all.length += tw.length
		all.lines += tw.lines
		all.times = append(all.times, tw.times...)
	}
	if all.routes == 0 {
		t.Fatal("no town routed")
	}
	t.Logf("covered cost %d, all towns: %s", g.CoveredCost(), all.summary())
}

// summary is one log line of tw.
func (tw *townCovered) summary() string {
	slices.Sort(tw.times)
	round := 0.0
	if tw.avoidable > 0 {
		round = tw.round / float64(tw.avoidable)
	}
	return fmt.Sprintf("%d routes (%d failed), %d under a roof, %d of them under eaves only; %d through a building (%d points; cell planner %d), %d avoidable (way round %.2fx), %d unknown; length %.0f (lines %.0f, %.3fx); time p50 %s, p99 %s",
		tw.routes, tw.failed, tw.roofed, tw.eaves, tw.indoor, tw.points, tw.cell, tw.avoidable, round, tw.unknown, tw.length, tw.lines, tw.length/tw.lines,
		tw.times[len(tw.times)/2].Round(time.Microsecond), tw.times[len(tw.times)*99/100].Round(time.Microsecond))
}

// coveredRun counts the points, every 16 units along route, whose cell is
// covered ground (coveredPoints), and the longest run of them in a row.
func coveredRun(p *Planner, route []location.Location) (points, run int) {
	var buf [block.MaxLayers]block.Cell
	in := 0
	for i := 1; i < len(route); i++ {
		a, b := route[i-1], route[i]
		steps := max(1, int(segLen(a, b)/16))
		for k := 0; k < steps; k++ {
			f := float64(k) / float64(steps)
			at := location.Location{X: a.X + int(f*float64(b.X-a.X)), Y: a.Y + int(f*float64(b.Y-a.Y)), Z: a.Z + int(f*float64(b.Z-a.Z))}
			if c, ok := p.Locate(at); ok && p.isCovered(c, &buf) {
				points++
				in++
				run = max(run, in)
			} else {
				in = 0
			}
		}
	}
	return points, run
}

// cellsRun is the longest run of covered cells in a row on the walk
// through cells.
func cellsRun(p *Planner, cells []Cell) int {
	var buf [block.MaxLayers]block.Cell
	run, in := 0, 0
	for _, c := range cells {
		if !p.isCovered(c, &buf) {
			in = 0
			continue
		}
		in++
		run = max(run, in)
	}
	return run
}

// cellsLength is the length of the walk through cells, step by step.
func cellsLength(cells []Cell) float64 {
	l := 0.0
	for i := 1; i < len(cells); i++ {
		l += segLen(cells[i-1].World(), cells[i].World())
	}
	return l
}
