package gear

import (
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The towns of townDatapack: Oren, where the bot stands, Giran, whose merchant sells the
// gear, and Aden for a test that wants a second town that sells it.
const (
	orenGK  = int32(30006)
	giranGK = int32(30059)
	adenGK  = int32(30060)

	giranFare = 1000
	adenFare  = 900
	backFare  = 800
)

var (
	orenTown  = Point{X: 2000}
	giranTown = Point{X: 90000}
	adenTown  = Point{X: 150000}
)

// townDatapack is datapackOf with the merchant spawned in Giran, a gatekeeper in Oren and
// one in Giran: the Oren one takes the bot to Giran for giranFare adena, the Giran one back
// for backFare.
func townDatapack() *datapack.Datapack {
	dp := datapackOf()
	dp.Spawnlist.Makers[0].Spawns = []datapack.Spawn{
		{NPCID: merchant, Positions: []datapack.Position{{X: 90100}}},
		{NPCID: orenGK, Positions: []datapack.Position{{X: orenTown.X}}},
		{NPCID: giranGK, Positions: []datapack.Position{{X: giranTown.X}}},
	}
	dp.NPCs[orenGK] = datapack.NPC{ID: orenGK, Type: "Gatekeeper"}
	dp.NPCs[giranGK] = datapack.NPC{ID: giranGK, Type: "Gatekeeper"}
	dp.Teleports = travel.TeleportTable{
		int(orenGK):  {tele(giranFare, 90100)},
		int(giranGK): {tele(backFare, 2100)},
	}
	return dp
}

// tele is a gatekeeper's destination landing at x for price adena.
func tele(price, x int) travel.Teleport {
	return travel.Teleport{Kind: travel.KindStandard, PriceID: int(adenaID), PriceCount: price, Location: location.Location{X: x}}
}

// addAden adds a third town, Aden, to dp: its merchant sells the gear too and the Oren
// gatekeeper takes the bot there for adenFare.
func addAden(dp *datapack.Datapack) {
	dp.NPCs[adenGK] = datapack.NPC{ID: adenGK, Type: "Gatekeeper"}
	m := dp.Spawnlist.Makers[0]
	m.Spawns = append(m.Spawns,
		datapack.Spawn{NPCID: adenGK, Positions: []datapack.Position{{X: adenTown.X}}},
		datapack.Spawn{NPCID: merchant, Positions: []datapack.Position{{X: 150100}}})
	dp.Teleports[int(orenGK)] = append(dp.Teleports[int(orenGK)], tele(adenFare, 150100))
	dp.Teleports[int(adenGK)] = []travel.Teleport{tele(backFare, 2100)}
}

// townRig is a rig over townDatapack (edited by edit) for a fighter with n adena at the
// origin, with a real gatekeeper trip.
func townRig(t *testing.T, n int32, edit func(dp *datapack.Datapack)) *rig {
	t.Helper()
	dp := townDatapack()
	if edit != nil {
		edit(dp)
	}
	r := newRigDP(t, dp, fighter, fighterClass, adena(n))
	r.withTrip()
	return r
}

// withTrip gives the rig a gatekeeper trip over its world, persona and configuration, as
// the kernel builds it. A test that edits the configuration after it calls it again.
func (r *rig) withTrip() {
	r.t.Helper()
	st := status.New(status.Deps{World: r.w, Persona: r.p, Cfg: r.cfg})
	r.trip = trip.New(trip.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Status: st})
	r.rebuild()
}

// farmsAtOren holds a spot of the bot's level by Oren alone: Giran has no spot of its level
// near it, so a bot left there needs the fare back.
func (r *rig) farmsAtOren() {
	r.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{
		{Maker: "oren", Center: datapack.Point{X: orenTown.X}, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 10},
	}, 1)
	r.withTrip()
}

// noWayBack leaves Giran's gatekeeper a destination that lands in no town: the town stays on
// the map and the bot left there has no way back.
func noWayBack(dp *datapack.Datapack) {
	dp.Teleports[int(giranGK)] = []travel.Teleport{tele(backFare, 500000)}
}
