package trip

import (
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang/shared/model/travel"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The geometry of the trip search tests, on the split navigation: the first
// gatekeeper stands at x 2000 of the bot's side of the wall, its second
// destination across it at travelDest, and the spot that fits the bot there
// (travelFar) is in straight line well within MaxTravel of the origin but in
// the other SCC, more than the spot snap past the wall so its centre never
// snaps to the west side. The present brain's travel_test.go uses the same.
const (
	travelDest = 9000
	travelFar  = 8700
)

// gate is a gatekeeper of the test travel map: its NPC, its place and the
// destinations of its list, by their index in it.
type gate struct {
	npc   int32
	at    Point
	dests []dest
}

type dest struct {
	index int
	at    Point
	price int32
}

// roxxy is the gatekeeper the plan tests start from: destination 0 on the
// bot's side of the wall for 18000, destination 2 across it for 1000.
func roxxy() gate {
	return gate{npc: 30006, at: Point{X: 2000}, dests: []dest{
		{index: 0, at: Point{X: 6000, Y: 7000}, price: 18000},
		{index: 2, at: Point{X: travelDest}, price: 1000},
	}}
}

// mapOf is the travel map of the gatekeepers gs (and the restart points, when
// not nil), built as the datapack's: the list of each holds a clan hall
// function (which the page does not show) where no destination is, so an index
// is its place in the whole list.
func mapOf(restarts *restart.Table, gs ...gate) *botclient.TravelMap {
	return mapWithDungeons(restarts, nil, gs...)
}

// dungeon is a Seven Signs dungeon gatekeeper of the test travel map, taking the
// bot from its place to a point: its alias names the side (enter_necropolis,
// enter_catacomb, exit_).
type dungeon struct {
	npc   int32
	alias string
	at    Point
	to    Point
}

// mapWithDungeons is mapOf with dungeon gatekeepers, which the map indexes past
// the standard ones.
func mapWithDungeons(restarts *restart.Table, ds []dungeon, gs ...gate) *botclient.TravelMap {
	dp := &datapack.Datapack{
		InstantTeleports: travel.InstantTable{},
		NPCs:             map[int32]datapack.NPC{},
		Spawnlist:        &datapack.Spawnlist{},
		Teleports:        travel.TeleportTable{},
		Restarts:         restarts,
	}
	maker := &datapack.Maker{Name: "towns"}
	for _, g := range gs {
		dp.NPCs[g.npc] = datapack.NPC{ID: g.npc, Type: "Gatekeeper"}
		maker.Spawns = append(maker.Spawns, datapack.Spawn{NPCID: g.npc, Positions: []datapack.Position{{X: g.at.X, Y: g.at.Y, Z: g.at.Z}}})
		var list []travel.Teleport
		for _, d := range g.dests {
			for len(list) <= d.index {
				list = append(list, travel.Teleport{Kind: travel.KindClanHallFunctionLevel1, PriceID: 57})
			}
			list[d.index] = travel.Teleport{Kind: travel.KindStandard, PriceID: 57, PriceCount: int(d.price), Location: location.Location{X: int(d.at.X), Y: int(d.at.Y), Z: int(d.at.Z)}}
		}
		dp.Teleports[int(g.npc)] = list
	}
	for _, d := range ds {
		dp.NPCs[d.npc] = datapack.NPC{ID: d.npc, Type: "DungeonGatekeeper", Alias: d.alias}
		maker.Spawns = append(maker.Spawns, datapack.Spawn{NPCID: d.npc, Positions: []datapack.Position{{X: d.at.X, Y: d.at.Y, Z: d.at.Z}}})
		dp.InstantTeleports[int(d.npc)] = []location.Location{{X: int(d.to.X), Y: int(d.to.Y), Z: int(d.to.Z)}}
	}
	dp.Spawnlist.Makers = []*datapack.Maker{maker}
	return botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
}

// farmSpotAt is a spot centred at (x, y) whose monsters span levels lo-hi, with
// a cap of max NPCs.
func farmSpotAt(name string, x, y int32, lo, hi, max int) datapack.Spot {
	return datapack.Spot{Maker: name, Center: datapack.Point{X: x, Y: y}, MinLevel: lo, MaxLevel: hi, MaximumNPCs: max}
}

// newPlanRig is a level 20 bot at the origin of the split navigation carrying
// adena, with the travel map of gs and the spot registry of sps (spawn
// multiplier 1), the trip built over a real walker and spots, so that
// navigation distances, spot points and the fit of the band are the present
// brain's.
func newPlanRig(t *testing.T, adena int32, gs []gate, sps ...datapack.Spot) *rig {
	t.Helper()
	r := newRig(t, adena)
	r.nav = splitNav(t)
	r.w.SetGround(r.nav.Engine)
	r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{}}, t0)
	r.p.IdleChance = 0
	r.p.Newbie.MaxLevel = 0
	r.cfg.Travel = mapOf(nil, gs...)
	r.cfg.Spots = botclient.NewSpotRegistry(sps, 1)
	return r
}

// here is the place of the bot on the navigation.
func (r *rig) here() walk.NavPoint {
	r.t.Helper()
	r.take()
	p, ok := r.wk.Locate(r.w.Self.Move().To())
	if !ok {
		r.t.Fatal("the bot stands off the navigation")
	}
	return p
}

// planned is the gatekeeper's NPC and the destination's index of the trip the
// rig's trip planned, 0 and -1 for none.
func (r *rig) planned() (npc int32, index int) {
	tr := r.take()
	if !tr.Active() {
		return 0, -1
	}
	return r.cfg.Travel.Gate(tr.Gatekeeper()).NPCID(), tr.Dest().Index()
}
