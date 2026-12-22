package botclient

import (
	"errors"
	"fmt"
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestOwnerTrainerRoutes replays, on the owner's geodata and nav cache, the
// walks to a trainer that home run a0f1252 logged as "trainer: try failed"
// with walk="unreachable: route budget" (#1051): from the bot's position to
// the walk's aim, as the walker plans it, with the walker's budget. Like the
// Seven Signs owner test it skips unless BOT_NAV_GEODATA, BOT_NAV_GEOENGINE,
// BOT_NAV_GEODATA_CACHE, BOT_NAV_CACHE and BOT_NAV_DATAPACK are set, and it
// never rebuilds a cache.
//
// The pairs that ran out of cells there because a seated end's later legs
// searched outside its cluster's box (Hierarchy.search: the weighted search
// floods every cell cheaper than the covered way in) route now, inside the
// budget. The Rune town pairs of the second table never could: their cell path
// takes a 400-unit ledge at (35500,-51000) that the step chain refuses along
// its whole run, the nearest layer of the column below it being the roof
// above. Since nav cache format 10 (#1397) the nav build joins cells the way
// the step chain does, so the halls are in no SCC of the town and the walk is
// ErrUnreachable at once (a budget of 1,000 cells ends in it too); the way in
// is the gatekeeper (TestOwnerTrainerHop).
func TestOwnerTrainerRoutes(t *testing.T) {
	n, _ := ownerSigns(t)
	pt := func(x, y, z int32) Point { return Point{X: x, Y: y, Z: z} }
	type pair struct {
		name      string
		from, aim Point
	}
	routes := []pair{
		{"rune 31322 from the castle level", pt(36728, -45880, 919), pt(38060, -46920, -1143)},
		{"rune 31327 from the castle level", pt(36728, -45880, 923), pt(37648, -46920, -1135)},
		{"rune 31327 talk stand point", pt(37649, -46920, 896), pt(37784, -46968, -1144)},
		{"rune 31325 from the castle level", pt(38996, -47717, 896), pt(36832, -46916, -1143)},
		{"rune 31322 from the upper street", pt(37998, -49595, 896), pt(38060, -46920, -1143)},
		{"goddard 31277", pt(148232, -55448, -2697), pt(149008, -52560, -2736)},
		{"goddard 31278", pt(147459, -56111, -2776), pt(148736, -52560, -2736)},
		{"schuttgart 31970", pt(90216, -140952, -1513), pt(86992, -146272, -1296)},
		{"giran 30117", pt(83720, 149384, -3378), pt(86472, 148848, -3392)},
		{"goddard-side 30683", pt(85176, 52344, -3504), pt(83676, 56144, -1520)},
		{"oren 30186", pt(81496, 63896, -3601), pt(79448, 57053, -1510)},
	}
	// gaps are the walks no step chain walks: the town to the halls.
	gaps := []pair{
		{"rune 31329 from the town", pt(44184, -47048, -762), pt(36528, -49024, -1104)},
		{"rune 31330 from the town", pt(44184, -47048, -760), pt(36448, -49072, -1104)},
		{"rune 31333 from the town", pt(44120, -47560, -768), pt(36548, -50064, -1104)},
		{"rune 31332 from the town", pt(44024, -47752, -770), pt(36336, -49904, -1104)},
	}
	for _, speed := range []float64{ownerRunSpeed, 190} {
		plan := ownerPlan(n, 0, walkBudget)
		plan.Lmax = speed * navEmax.Seconds()
		route := func(p pair, budget int) ([]location.Location, error) {
			from, aim := toLoc(p.from), toLoc(p.aim)
			c, ok := plan.Locate(aim)
			if !ok {
				return nil, fmt.Errorf("aim %v is not walkable", p.aim)
			}
			aim.Z = int(c.Z)
			plan := plan
			plan.Budget = budget
			return n.Hier.Route(&plan, from, aim, n.Closed())
		}
		t.Run(fmt.Sprintf("run speed %.0f", speed), func(t *testing.T) {
			for _, p := range routes {
				t.Run(p.name, func(t *testing.T) {
					r, err := route(p, walkBudget)
					if err != nil {
						t.Fatalf("%v to %v: %v within %d cells", p.from, p.aim, err, walkBudget)
					}
					line := horizontalDist(toLoc(p.from), toLoc(p.aim))
					t.Logf("%d points, %.0f units over a line of %.0f", len(r), routeLength(r), line)
				})
			}
			for _, p := range gaps {
				t.Run(p.name, func(t *testing.T) {
					if r, err := route(p, 1000); !errors.Is(err, nav.ErrUnreachable) {
						t.Fatalf("%v to %v: %v (%d points), want ErrUnreachable at once", p.from, p.aim, err, len(r))
					}
				})
			}
		})
	}
}
