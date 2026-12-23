package party

import (
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang/shared/model/travel"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The places of #1077 and #1225 (aCis_datapack spawnlist and restartPointAreas.xml):
// the Turek spot is nearest Gludin, and its region lands in Gludio.
var (
	turek       = Point{X: -63281, Y: 101365}
	gludinGK    = Point{X: -80752, Y: 149776}
	gludioGK    = Point{X: -12736, Y: 122816}
	gludioSpawn = Point{X: -14288, Y: 122752}
	// townGK is the one town of leashMap, away from the navigation fixture's ground.
	townGK = Point{X: 4000, Y: 2000}
)

const (
	scrollObj = int32(0x30000010)
)

// townMap is a travel map of gatekeepers at the towns, each taking the bot to the
// next, with the restart point of the Turek spot's map tile (gludio_castle_town,
// landing in Gludio) when restarts is set.
func townMap(towns []Point, restarts bool) *botclient.TravelMap {
	at := func(p Point) []datapack.Position { return []datapack.Position{{X: p.X, Y: p.Y}} }
	dp := &datapack.Datapack{NPCs: map[int32]datapack.NPC{}, Spawnlist: &datapack.Spawnlist{}}
	tp := travel.TeleportTable{}
	var spawns []datapack.Spawn
	for i, town := range towns {
		id := int32(30006 + i)
		dp.NPCs[id] = datapack.NPC{ID: id, Type: "Gatekeeper"}
		spawns = append(spawns, datapack.Spawn{NPCID: id, Positions: at(town)})
		next := towns[(i+1)%len(towns)]
		tp[int(id)] = []travel.Teleport{{Kind: travel.KindStandard, PriceID: 57, PriceCount: 1000, Location: location.Location{X: int(next.X), Y: int(next.Y)}}}
	}
	dp.Spawnlist.Makers = []*datapack.Maker{{Name: "towns", Spawns: spawns}}
	dp.Teleports = tp
	if restarts {
		dp.Restarts = &restart.Table{Points: []restart.Point{{
			Name: "gludio_castle_town", MapRegions: []location.Point{{X: 18, Y: 21}},
			Points: []location.Location{{X: int(gludioSpawn.X), Y: int(gludioSpawn.Y)}},
		}}}
	}
	return botclient.NewTravelMap(dp, botclient.SupplyConfig{})
}

// leashMap is the one town of the town tests, at townGK.
func leashMap(testing.TB) *botclient.TravelMap { return townMap([]Point{townGK}, false) }

// turekMap is the Turek spot's two towns, Gludio and Gludin, with the restart point.
func turekMap() *botclient.TravelMap { return townMap([]Point{gludioGK, gludinGK}, true) }
