package botclient

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// reachRouteRange is how far from a town point TestOwnerReachTable routes
// to a place: the range of the town drop probe (nav.TestOwnerTownDrops).
const reachRouteRange = 20000

// reachPlace is one place of TestOwnerReachTable.
type reachPlace struct {
	kind, name string
	at         Point
}

// TestOwnerReachTable writes, for the owner's geodata and the nav cache in
// BOT_NAV_CACHE, which places each town point reaches (#1397): the spots,
// gatekeepers, shops, trainers and warehouse keepers the home run's walks
// aim at. Each line of the file named by BOT_NAV_REACH_OUT is
//
//	kind, place, x, y, z, town, same, one-way, route
//
// where same is the SCC test and one-way the Reachable test of the hierarchy
// between the town point's cell and the place's (the cell Locate gives the
// point, else the walkable cell nearest it within talkReach, as
// walker.target takes it), and route is "ok", "unreachable" or the error of
// the walker's own Route (the walker's planner and budget) for a place within
// reachRouteRange, "-" beyond it or when the two are in no one SCC. Run it
// against the cache before a nav change and the one after, and compare the
// two files by line: a place whose route was "ok" and is not any more is a
// walk lost, which the step chain must justify. It skips unless
// BOT_NAV_REACH_OUT and the owner probes' variables (ownerSigns) are set.
func TestOwnerReachTable(t *testing.T) {
	out := os.Getenv("BOT_NAV_REACH_OUT")
	if out == "" {
		t.Skip("BOT_NAV_REACH_OUT not set: the reach table is written on the owner's data only")
	}
	n, d := ownerSigns(t)
	m := NewTravelMap(d, DefaultSupplyConfig())
	places := reachPlaces(d, m)
	towns := m.Towns()
	slices.SortFunc(towns, func(a, b Point) int { return strings.Compare(fmt.Sprint(a), fmt.Sprint(b)) })
	plan := ownerPlan(n, 0, walkBudget)
	h := n.Hier
	cellOf := func(at Point, radius float64) (nav.Cell, nav.Member, bool) {
		loc := toLoc(at)
		c, ok := plan.Locate(loc)
		if ok {
			if mem, err := h.Locate(c, nil); err == nil {
				return c, mem, true
			}
		}
		if c, ok = plan.NearestWalkable(loc, radius); ok {
			if mem, err := h.Locate(c, nil); err == nil {
				return c, mem, true
			}
		}
		return nav.Cell{}, nav.Member{}, false
	}
	// Two towns at a time: the hierarchy is shared by every bot of a run, each
	// worker plans on a copy of the planner.
	results := make([]townReach, len(towns))
	var wg sync.WaitGroup
	jobs := make(chan int)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			wplan := plan
			for i := range jobs {
				results[i] = reachTown(n, &wplan, towns[i], places, cellOf)
				t.Logf("town %v done", towns[i])
			}
		}()
	}
	for i := range towns {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	var sb strings.Builder
	counts := map[string][3]int{}
	for _, r := range results {
		sb.WriteString(r.lines)
		for k, c := range r.counts {
			cnt := counts[k]
			for j := range cnt {
				cnt[j] += c[j]
			}
			counts[k] = cnt
		}
	}
	if err := os.WriteFile(out, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	for kind, c := range counts {
		t.Logf("%s: %d town-place pairs, %d in one SCC, %d routed", kind, c[0], c[1], c[2])
	}
}

// townReach is one town's lines of TestOwnerReachTable and its counts.
type townReach struct {
	lines  string
	counts map[string][3]int
}

// reachTown is one town's lines of TestOwnerReachTable and its counts per
// kind of place: pairs, pairs in one SCC and routes that succeeded.
func reachTown(n *Nav, plan *nav.Planner, town Point, places []reachPlace,
	cellOf func(Point, float64) (nav.Cell, nav.Member, bool),
) (res townReach) {
	res.counts = map[string][3]int{}
	h := n.Hier
	tc, tm, ok := cellOf(town, walkSlop)
	if !ok {
		return res
	}
	var sb strings.Builder
	name := fmt.Sprintf("%d,%d,%d", town.X, town.Y, town.Z)
	from := toLoc(town)
	from.Z = int(tc.Z)
	for _, pl := range places {
		c, pm, ok := cellOf(pl.at, talkReach)
		same, one, route := false, false, "-"
		if ok {
			same, one = h.SameSCC(tm, pm), h.Reachable(tm, pm)
			if same && Dist2D(town, pl.at) <= reachRouteRange {
				to := toLoc(pl.at)
				to.Z = int(c.Z)
				route = "ok"
				if _, err := h.Route(plan, from, to, n.Closed()); errors.Is(err, nav.ErrUnreachable) {
					route = "unreachable"
				} else if err != nil {
					route = err.Error()
				}
			}
		} else {
			route = "no-cell"
		}
		fmt.Fprintf(&sb, "%s\t%s\t%d\t%d\t%d\t%s\t%t\t%t\t%s\n", pl.kind, pl.name, pl.at.X, pl.at.Y, pl.at.Z, name, same, one, route)
		cnt := res.counts[pl.kind]
		cnt[0]++
		if same {
			cnt[1]++
		}
		if route == "ok" {
			cnt[2]++
		}
		res.counts[pl.kind] = cnt
	}
	res.lines = sb.String()
	return res
}

// reachPlaces are the places of TestOwnerReachTable: the spots by their
// maker, then the NPC spawns of each kind the home run's errands walk to (the
// gatekeepers, the merchants a bot can open, the trainers of any class and the
// warehouse keepers), each place once, in a fixed order.
func reachPlaces(d *datapack.Datapack, m *TravelMap) []reachPlace {
	var places []reachPlace
	for _, s := range d.Spots() {
		places = append(places, reachPlace{"spot", s.Maker, Point{X: int32(s.Center.X), Y: int32(s.Center.Y), Z: int32(s.Z)}})
	}
	npcs := func(kind string, ids map[int32]bool) {
		sorted := make([]int32, 0, len(ids))
		for id := range ids {
			sorted = append(sorted, id)
		}
		slices.Sort(sorted)
		for _, id := range sorted {
			for _, at := range m.spawns[id] {
				places = append(places, reachPlace{kind, fmt.Sprintf("%d %s", id, d.NPCs[id].Name), at})
			}
		}
	}
	gates := map[int32]bool{}
	for _, g := range m.gatekeepers {
		gates[g.npcID] = true
	}
	npcs("gatekeeper", gates)
	shops := map[int32]bool{}
	for id := range m.shops {
		shops[id] = true
	}
	npcs("shop", shops)
	trainers := map[int32]bool{}
	for _, ids := range m.trainers {
		for _, id := range ids {
			trainers[id] = true
		}
	}
	npcs("trainer", trainers)
	npcs("warehouse", m.keepers)
	return places
}
