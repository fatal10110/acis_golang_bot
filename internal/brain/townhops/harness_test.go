package townhops

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"
	"github.com/fatal10110/acis_golang/shared/model/zone"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID  = int32(0x10000001)
	adenaID = int32(57)
	// The gatekeepers of townsMap: home's at x 2000, the far town's at x 95500
	// and the farthest one's at x -50500.
	homeKeeper, farKeeper, awayKeeper = int32(30006), int32(30059), int32(30080)
)

// town is the town of the bot at the rig's start, and far the other one a hop
// takes it to.
var (
	town = botclient.Point{X: 2000}
	far  = botclient.Point{X: 95500}
)

// townsMap has gatekeeper 30006 in the bot's town at (2000, 0), 30059 in another
// town at (95500, 0) and 30080 in a third at (-50500, 0). 30006's destinations:
// index 0 the third town at (-50000, 0) for 18000 adena, index 1 the town of
// 30059 for 1000, index 2 its own town for nothing and index 3 a hunting ground
// with no gatekeeper for 100. zones are the town zones of the map.
func townsMap(zones ...datapack.Zone) *botclient.TravelMap {
	spawn := func(id, x int32) datapack.Spawn {
		return datapack.Spawn{NPCID: id, Positions: []datapack.Position{{X: x}}}
	}
	std := func(price, x int) travel.Teleport {
		return travel.Teleport{Kind: travel.KindStandard, PriceID: 57, PriceCount: price, Location: location.Location{X: x}}
	}
	dp := &datapack.Datapack{
		NPCs: map[int32]datapack.NPC{
			homeKeeper: {ID: homeKeeper, Type: "Gatekeeper"}, farKeeper: {ID: farKeeper, Type: "Gatekeeper"},
			awayKeeper: {ID: awayKeeper, Type: "Gatekeeper"},
		},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "towns", Spawns: []datapack.Spawn{
			spawn(homeKeeper, 2000), spawn(farKeeper, 95500), spawn(awayKeeper, -50500),
		}}}},
		Teleports: travel.TeleportTable{
			int(homeKeeper): {std(18000, -50000), std(1000, 95000), std(0, 2500), std(100, 60000)},
			int(farKeeper):  {std(1000, 2000)},
			int(awayKeeper): {std(18000, 2000)},
		},
		Zones: datapack.Zones{Towns: zones},
	}
	return botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
}

// rotaPolicy is a town policy whose spells are fixed: a town spell of stay, a
// farming spell of farm, and no hop within the test.
func rotaPolicy(stay, farm time.Duration) botclient.TownPolicy {
	return botclient.TownPolicy{
		HopMin: 24 * time.Hour, HopMax: 24 * time.Hour, MaxPrice: 50000, Reach: 8000,
		StayMin: stay, StayMax: stay, FarmMin: farm, FarmMax: farm,
	}
}

// rig is a TownHops as the kernel builds it: a bot at x 0 with adena and the
// town persona on a map of three towns, with the trip, the spots and the status
// below it and no spot registry.
type rig struct {
	t   *testing.T
	w   *botclient.World
	p   *botclient.Persona
	cfg *botclient.BrainConfig
	tr  *trip.Trip
	sp  *spots.Spots
	th  *TownHops
	reg *botclient.SpotRegistry
}

// newRig is a level 5 bot at the origin carrying adena, hopping a minute after
// its first decision (HopMin and HopMax a minute).
func newRig(t *testing.T, adena int32, zones ...datapack.Zone) *rig {
	t.Helper()
	p := botclient.TownPersona()
	p.Town.HopMin, p.Town.HopMax = time.Minute, time.Minute
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", Level: 5, RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	if adena > 0 {
		w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000060, TemplateID: adenaID, Count: adena}}}, t0)
	}
	cfg := &botclient.BrainConfig{Persona: p, Travel: townsMap(zones...)}
	r := &rig{t: t, w: w, p: &cfg.Persona, cfg: cfg}
	r.tr = trip.New(trip.Deps{World: w, Persona: r.p, Cfg: cfg})
	r.sp = spots.New(spots.Deps{World: w, Persona: r.p, Cfg: cfg})
	st := status.New(status.Deps{World: w, Persona: r.p, Cfg: cfg})
	r.th = New(Deps{World: w, Persona: r.p, Cfg: cfg, Rand: rand.New(rand.NewPCG(1, 2)), Trip: r.tr, Spots: r.sp, Status: st})
	return r
}

// spotAt gives the brain a spot registry with one spot "s" of the bot's level at
// (x, 0), and claims nothing.
func (r *rig) spotAt(x int32) {
	r.t.Helper()
	r.reg = botclient.NewSpotRegistry([]datapack.Spot{
		{Maker: "s", Center: datapack.Point{X: x}, MinLevel: 4, MaxLevel: 6, MaximumNPCs: 9},
	}, 1)
	r.cfg.Spots = r.reg
}

// moveTo puts the bot at p.
func (r *rig) moveTo(p botclient.Point) {
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: p, Fast: true}, t0)
}

// cuboid is a town zone over x0..x1 and y0..y1.
func cuboid(t *testing.T, x0, x1, y0, y1 int) datapack.Zone {
	t.Helper()
	f, err := zone.NewCuboid(x0, x1, y0, y1, -1000, 1000)
	if err != nil {
		t.Fatal(err)
	}
	z, err := datapack.NewZone(f)
	if err != nil {
		t.Fatal(err)
	}
	return z
}
