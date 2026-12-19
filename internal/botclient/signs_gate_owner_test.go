package botclient

import (
	"fmt"
	"log/slog"
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// The owner tests of the Seven Signs dungeon gatekeepers (#1064) read the
// owner's geodata and nav cache, so they skip unless BOT_NAV_GEODATA,
// BOT_NAV_GEOENGINE, BOT_NAV_GEODATA_CACHE, BOT_NAV_CACHE and
// BOT_NAV_DATAPACK (the xml directory) are set. They never rebuild a cache.

// ownerRunSpeed is the run speed the owner probes size the planner's step
// limit on (Lmax = run speed times navEmax, 26 units): a level 1 character's.
const ownerRunSpeed = 130

// ownerSigns opens the owner's navigation and datapack.
func ownerSigns(t *testing.T) (*Nav, *datapack.Datapack) {
	t.Helper()
	env := func(k string) string {
		v := os.Getenv(k)
		if v == "" {
			t.Skipf("%s not set: the owner-geodata test runs locally only", k)
		}
		return v
	}
	files := NavFiles{
		Geodata: env("BOT_NAV_GEODATA"), Geoengine: env("BOT_NAV_GEOENGINE"),
		Cache: env("BOT_NAV_GEODATA_CACHE"), NavCache: env("BOT_NAV_CACHE"), LRUBytes: nav.DefaultMemberCacheBytes,
	}
	xmlDir := env("BOT_NAV_DATAPACK")
	n, closeNav, err := OpenNav(files, xmlDir, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeNav)
	d, err := datapack.Load(xmlDir)
	if err != nil {
		t.Fatal(err)
	}
	return n, d
}

// ownerSwim is the longest stretch of water a bot of race and class with
// full HP may swim (Brain.followSwim): its swim speed, 50, times swimBudget.
func ownerSwim(race, classID int32) float64 {
	s := &SelfState{Race: race, ClassID: classID, HP: 4000, MaxHP: 4000}
	return 50 * swimBudget(s, 0, 0).Seconds()
}

// ownerPlan is a walker's planner with the owner probes' limits.
func ownerPlan(n *Nav, swim float64, budget int) nav.Planner {
	plan := newWalker(n).plan
	plan.Lmax = ownerRunSpeed * navEmax.Seconds()
	plan.CollisionHeight = defaultCollisionHeight
	plan.Swim, plan.Budget = swim, budget
	return plan
}

// TestOwnerSignsGateRoutes probes, on the owner's data, the way on foot from
// each Seven Signs necropolis and catacomb entrance's surface destination to
// its Dungeon Gatekeeper's fixed spawn (#1064, #1318). The surface
// destination is the nearest STANDARD teleport destination 1500 to 2000
// above the gatekeeper, as every ziggurat's gatekeeper stands about 1728
// under it. For each of the 14 gatekeepers it asserts:
//
//   - the hierarchy has no route, doors open or as spawned (it never swims);
//   - the cell planner with one breath (1200 units, walker.breath) finds
//     none either;
//   - the swimming cell planner routes it in three legs, each within the
//     walker's own budget of 400000 cells: the destination to the shaft's
//     floor, to the tunnel's middle, to the gatekeeper over the ziggurat's two
//     small water zones. The dive of the shaft is no fall for a swimmer
//     (Planner.fall), so no leg floods the world. The whole way's longest
//     swim stays within the budget of every race's fighter or mage at full
//     HP (swimBudget, #1301: 8427 units for an elf mage, the tightest);
//   - the member's trip search still cannot take the gatekeeper as a leg from
//     the destination (navDistance false, the dry hierarchy's), and no ssq_*
//     spot within 3000 of it is in the destination's SCC either, so a member
//     plans no trip that never completes. That last line flips with the
//     trip search's swim-aware distance (follow-up of #1318).
func TestOwnerSignsGateRoutes(t *testing.T) {
	n, d := ownerSigns(t)
	m := NewTravelMap(d, DefaultSupplyConfig())
	var dests []Point
	for _, list := range d.Teleports {
		for _, tp := range list {
			if tp.Kind == travel.KindStandard && n.Engine.HasGeo(tp.X, tp.Y) {
				dests = append(dests, locationPoint(tp.Location))
			}
		}
	}
	oneBreath, dwarfFighter := 50*swimBreath.Seconds(), ownerSwim(4, 0)
	races := []struct {
		name string
		swim float64
	}{{"elf mage", ownerSwim(1, 26)}, {"human fighter", ownerSwim(0, 0)}, {"dwarf fighter", dwarfFighter}}
	t.Logf("swim budgets at full HP: one breath %.0f, elf mage %.0f, human fighter %.0f, dwarf fighter %.0f",
		oneBreath, races[0].swim, races[1].swim, dwarfFighter)
	var gates int
	for _, g := range m.dungeonGates {
		if g.seal == 0 {
			continue
		}
		gates++
		var near []Point
		for _, p := range dests {
			if dz := p.Z - g.at.Z; dz > 1500 && dz < 2000 {
				near = append(near, p)
			}
		}
		if len(near) == 0 {
			t.Fatalf("gatekeeper %d at %v: no standard destination 1500 to 2000 above it", g.npcID, g.at)
		}
		slices.SortFunc(near, func(a, b Point) int {
			return int(horizontalDist(toLoc(a), toLoc(g.at)) - horizontalDist(toLoc(b), toLoc(g.at)))
		})
		from := near[0]
		t.Run(fmt.Sprint(g.npcID), func(t *testing.T) {
			to := toLoc(g.at)
			t.Logf("gatekeeper %d at %v, surface destination %v (%.0f away, %.0f above)", g.npcID, g.at, from,
				horizontalDist(toLoc(from), to), float64(from.Z-g.at.Z))
			plan := ownerPlan(n, 0, 4_000_000)
			for _, doors := range []struct {
				name   string
				closed func(int) bool
			}{{"open", nil}, {"spawned", n.Closed()}} {
				if r, err := n.Hier.Route(&plan, toLoc(from), to, doors.closed); err == nil {
					t.Errorf("hierarchy doors %s: a route of %d points, %.0f units", doors.name, len(r), routeLength(r))
				}
			}
			one := ownerPlan(n, oneBreath, 4_000_000)
			if r, err := one.Route(toLoc(from), to); err == nil {
				t.Errorf("cell planner swim %.0f: a route of %d points, %.0f units", oneBreath, len(r), routeLength(r))
			}
			t.Logf("legs over the ziggurat's water zones, %d cells, swim %.0f:", walkBudget, dwarfFighter)
			route := ownerChain(t, n, d.WaterZones, from, g.at, dwarfFighter)
			if len(route) > 0 {
				swimmer := ownerPlan(n, dwarfFighter, walkBudget)
				longest := swimmer.LongestSwim(route)
				t.Logf("the way in: %d points, %.0f units, longest swim %.0f", len(route), routeLength(route), longest)
				for _, r := range races {
					if longest > r.swim {
						t.Errorf("longest swim %.0f is over a %s's budget %.0f at full HP", longest, r.name, r.swim)
					}
				}
			}
			ownerSignsTrip(t, n, d, from, g)
		})
	}
	if gates != 14 {
		t.Fatalf("%d necropolis and catacomb gatekeepers with a fixed spawn, want 14", gates)
	}
}

// ownerSignsTrip checks that a member standing at from plans no trip over
// gatekeeper g: its place is not in from's SCC (navDistance), and neither is
// any ssq_* spot within 3000 of it.
func ownerSignsTrip(t *testing.T, n *Nav, d *datapack.Datapack, from Point, g Gatekeeper) {
	t.Helper()
	b, _, _ := newNavBrain(t, n, DefaultPersona(), from)
	here, ok := b.locatePlace(from)
	if !ok {
		t.Fatalf("surface destination %v is not walkable", from)
	}
	if at, ok := b.locatePlace(g.at); !ok {
		t.Errorf("gatekeeper %v is not walkable", g.at)
	} else if dist, ok := b.navDistance(here, at); ok {
		t.Errorf("the trip search reaches gatekeeper %d, %.0f units from the destination", g.npcID, dist)
	}
	var spots int
	for _, sp := range d.Spots() {
		c := Point{X: sp.Center.X, Y: sp.Center.Y, Z: sp.Z}
		if !datapack.SevenSignsEvent(sp.Event) || horizontalDist(toLoc(c), toLoc(g.at)) > 3000 {
			continue
		}
		at, ok := b.locatePlace(c)
		if !ok {
			continue
		}
		spots++
		if dist, ok := b.navDistance(here, at); ok {
			t.Errorf("spot %s (%s) is %.0f units from the destination of gatekeeper %d", sp.Maker, sp.Event, dist, g.npcID)
		}
	}
	t.Logf("trip search: gatekeeper not reachable; %d ssq spots within 3000 of it, none reachable", spots)
}

// ownerChain logs the legs from the surface destination from to the
// gatekeeper at gate over the ziggurat's two small water zones (the shaft,
// the taller, and the tunnel): from to the shaft's floor, to the tunnel's
// middle, to the gatekeeper, each leg planned from where the one before
// ended, with a swim of swim and the walker's budget, and its longest swim.
func ownerChain(t *testing.T, n *Nav, zones []datapack.WaterZone, from, gate Point, swim float64) []location.Location {
	t.Helper()
	near := func(z datapack.WaterZone, p Point) bool {
		return p.X >= z.X1-1500 && p.X <= z.X2+1500 && p.Y >= z.Y1-1500 && p.Y <= z.Y2+1500
	}
	var small []datapack.WaterZone
	for _, z := range zones {
		if (near(z, from) || near(z, gate)) && z.X2-z.X1 < 1600 && z.Y2-z.Y1 < 1600 {
			small = append(small, z)
		}
	}
	if len(small) != 2 {
		t.Errorf("%d small water zones near the gatekeeper, want its shaft and its tunnel", len(small))
		return nil
	}
	if small[0].MaxZ-small[0].MinZ < small[1].MaxZ-small[1].MinZ {
		small[0], small[1] = small[1], small[0]
	}
	plan := ownerPlan(n, swim, walkBudget)
	floor := func(z datapack.WaterZone) location.Location {
		return location.Location{X: int(z.X1+z.X2) / 2, Y: int(z.Y1+z.Y2) / 2, Z: int(z.MinZ) + 50}
	}
	at := toLoc(from)
	route := []location.Location{at}
	for _, s := range []struct {
		name string
		to   location.Location
	}{{"shaft floor", floor(small[0])}, {"tunnel middle", floor(small[1])}, {"gatekeeper", toLoc(gate)}} {
		start := time.Now()
		r, err := plan.Route(at, s.to)
		t.Logf("  to %-13s %s, longest swim %.0f (%.1fs)", s.name, ownerOutcome(r, err), plan.LongestSwim(r), time.Since(start).Seconds())
		if err != nil {
			t.Errorf("no route to the %s: %v", s.name, err)
			return nil
		}
		route = append(route, r[1:]...)
		at = r[len(r)-1]
	}
	return route
}

func ownerOutcome(r []location.Location, err error) string {
	if err != nil {
		return "refused: " + err.Error()
	}
	return fmt.Sprintf("route of %d points, %.0f units", len(r), math.Round(routeLength(r)))
}

// TestOwnerSignsShaft checks the first necropolis's way down, the finding
// behind the issue's correction (#1064): the surface ramp runs into the
// shaft's water zone (zone 82, top -3434), and the server's own move check
// (the shared engine's CanMove, what a player's move runs,
// move/creature.go resolvePathLocked) lets a swimmer in the ramp's last
// water cell go on down to the shaft's floor 2200 units below. The planner
// takes that dive as a swim, not a fall (#1318), so each leg of the way to
// the gatekeeper, planned from where the one before ended, routes within the
// walker's budget of 400000 cells.
func TestOwnerSignsShaft(t *testing.T) {
	n, _ := ownerSigns(t)
	plan := ownerPlan(n, ownerSwim(4, 0), walkBudget)
	ramp := location.Location{X: -41568, Y: 206560, Z: -3448}
	below := location.Location{X: -41568, Y: 206528, Z: -5656}
	if !plan.WetAt(ramp) {
		t.Errorf("the ramp cell at %v is not in water", ramp)
	}
	c, ok := plan.Locate(ramp)
	if w := c.World(); !ok || !n.Engine.CanMove(w.X, w.Y, w.Z, below.X, below.Y, below.Z) {
		t.Errorf("the server's CanMove refuses the dive from the ramp cell %v to the shaft floor %v", c, below)
	}
	at := location.Location{X: -41184, Y: 206752, Z: -3357}
	for _, s := range []struct {
		name string
		to   location.Location
	}{
		{"ramp", ramp},
		{"shaft floor", location.Location{X: -41568, Y: 206368, Z: -5656}},
		{"tunnel start", location.Location{X: -41568, Y: 206800, Z: -5700}},
		{"tunnel middle", location.Location{X: -41568, Y: 207424, Z: -5700}},
		{"tunnel end", location.Location{X: -41568, Y: 208100, Z: -5700}},
		{"gatekeeper", location.Location{X: -41568, Y: 209344, Z: -5085}},
	} {
		start := time.Now()
		r, err := plan.Route(at, s.to)
		t.Logf("to %-13s %s, longest swim %.0f (%.1fs)", s.name, ownerOutcome(r, err), plan.LongestSwim(r), time.Since(start).Seconds())
		if err != nil {
			t.Errorf("no route to the %s: %v", s.name, err)
			continue
		}
		at = r[len(r)-1]
	}
}
