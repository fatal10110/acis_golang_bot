package market

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestDemandPublishFromOneWayGround bounds the work of one publish from
// one-way-out ground (#1717): a platform the bot can only drop off, spots of
// the watched monsters on both sides of a wall nothing crosses. The whole of
// what the platform reaches is walked once, however many cells and spots are
// asked about; a spot with no cell of it near is not walked; and a spot of
// several watched monsters is asked once.
func TestDemandPublishFromOneWayGround(t *testing.T) {
	terrain := (&geotest.Terrain{}).Raise(512, 0, 515, block.RegionBlocksY*block.CellsY-1, geotest.Wall).
		Raise(80, 100, 90, 110, geotest.Plateau)
	n, err := buildTestNav(terrain, navWindow(0, 0, 3, 1))
	if err != nil {
		t.Fatal(err)
	}
	// Three monsters, each at every spot: two spots the bot reaches, two it
	// does not.
	mobs := func() []datapack.Mob {
		var out []datapack.Mob
		for i := range int32(3) {
			out = append(out, datapack.Mob{NPCID: partyNPC + i, Level: 22, Count: 2, Combat: datapack.Combat{HP: 300, PDef: 80, MDef: 50}})
		}
		return out
	}
	list := []datapack.Spot{
		spotOf("near", 3000, 22, 24, 9), spotOf("beyond", eastX, 22, 24, 9),
		spotOf("west", 5000, 22, 24, 9), spotOf("further beyond", 14000, 22, 24, 9),
	}
	for i := range list {
		list[i].Center.Y = 2000
		list[i].Monsters = mobs()
	}
	r, _, _ := leaderRig(t, "near", list...)
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 1368, Y: 1688, Z: int32(geotest.Plateau)}, Fast: true}, t0)
	wk := walk.New(r.w, &fakeClock{now: t0}, nil, r.metrics, n, walk.Hooks{})
	r.m.d.Walker = wk
	r.m.d.Spots = spots.New(spots.Deps{
		World: r.w, Persona: r.p, Cfg: r.cfg, Walker: wk,
		Build: func() facts.Build { return facts.Build{} },
		Hooks: spots.Hooks{Profile: func() charmodel.Profile {
			return charmodel.Profile{MaxHP: 1500, PAtk: 200, PAtkSpd: 400, Accuracy: 60, Evasion: 50, PDef: 250}
		}},
	})
	if here, ok := r.m.locate(t0); !ok || here.M.Kind() != nav.OneWayOut {
		t.Fatalf("the bot is not on one-way-out ground: %v", ok)
	}
	reg := botclient.NewStoreRegistry([]Point{{}}, r.tm, 5, 150)
	r.cfg.Market = reg
	reg.SetDrive(&botclient.DriveBoard{Watch: []int32{partyNPC, partyNPC + 1, partyNPC + 2}})

	publish := func(k int) (nav.CacheStats, nav.CacheStats) {
		t.Helper()
		before := n.Hier.Stats()
		var st botclient.Status
		r.m.DemandStatus(&st, t0.Add(demandGap*time.Duration(k)))
		if len(st.OrderKills) != 3 {
			t.Fatalf("publish %d: kill times %+v, want the three watched monsters'", k, st.OrderKills)
		}
		for _, o := range st.OrderKills {
			if !slices.Equal(o.Spots, []string{"near", "west"}) {
				t.Errorf("publish %d: monster %d at %v, want the two spots on the bot's side", k, o.NPC, o.Spots)
			}
		}
		return before, n.Hier.Stats()
	}
	before, after := publish(0)
	if got := after.Searches - before.Searches; got != 1 {
		t.Errorf("the first publish walked the condensation %d times, want 1", got)
	}
	// Once the places are known, a publish asks each of the four spots its
	// centre once and walks no cells: a few Locates more for where it stands.
	before, after = publish(1)
	if got := after.Searches - before.Searches; got != 0 {
		t.Errorf("a publish from the same ground walked the condensation %d times", got)
	}
	if got := after.Places - before.Places; got != uint64(len(list)) {
		t.Errorf("%d spot centres asked of the place table, want %d", got, len(list))
	}
	if got := after.Pinned + after.Cached + after.Computed - before.Pinned - before.Cached - before.Computed; got > 4 {
		t.Errorf("located %d cells", got)
	}
}
