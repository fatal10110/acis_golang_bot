package training

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The hop's fixture, on the split navigation (nav_fixture_test.go): the bot's
// home west of the wall, the gatekeeper beside it whose destination hopIndex
// lands at hopLanding for 1000 adena, the trainer's spawn there, and, when the
// rig has a way back, the gatekeeper beside the landing whose destination
// backIndex lands at hopHome. The present brain's FixtureTrainerHop.
var (
	hopSpawn   = Point{X: 9200}
	hopLanding = Point{X: 9000}
	hopBackGK  = Point{X: 9600}
	hopHome    = Point{X: 1500}
)

const (
	gatekeeperNPC = int32(30006)
	gatekeeperObj = int32(0x20000030)
	backNPC       = int32(30059)
	hopIndex      = 2
	backIndex     = 1
	adenaID       = int32(57)
	// secondTrainer is the other trainer of the mystics, spawned east of the
	// first.
	secondTrainer = int32(30030)
)

// hopMap is the travel map of the fixture: the gatekeeper at x 2000 with a
// destination for 18000 on the bot's side and one across the wall for 1000, the
// trainers' spawns across it, and, with wayBack, the way home from there. An
// index is its place in the gatekeeper's whole list, as the datapack's, which
// holds a clan hall function where no destination is.
func hopMap(wayBack bool) *botclient.TravelMap {
	dp := &datapack.Datapack{
		InstantTeleports: travel.InstantTable{},
		NPCs:             map[int32]datapack.NPC{gatekeeperNPC: {ID: gatekeeperNPC, Type: "Gatekeeper"}, backNPC: {ID: backNPC, Type: "Gatekeeper"}},
		Spawnlist:        &datapack.Spawnlist{},
		Teleports:        travel.TeleportTable{},
	}
	spawn := func(id int32, at Point) datapack.Spawn {
		return datapack.Spawn{NPCID: id, Positions: []datapack.Position{{X: at.X, Y: at.Y, Z: at.Z}}}
	}
	list := func(n int, dests map[int]travel.Teleport) []travel.Teleport {
		out := make([]travel.Teleport, n)
		for i := range out {
			out[i] = travel.Teleport{Kind: travel.KindClanHallFunctionLevel1, PriceID: 57}
			if d, ok := dests[i]; ok {
				out[i] = d
			}
		}
		return out
	}
	std := func(price int, at Point) travel.Teleport {
		return travel.Teleport{Kind: travel.KindStandard, PriceID: 57, PriceCount: price, Location: location.Location{X: int(at.X), Y: int(at.Y), Z: int(at.Z)}}
	}
	maker := &datapack.Maker{Name: "towns", Spawns: []datapack.Spawn{spawn(gatekeeperNPC, Point{X: 2000}), spawn(trainerNPC, hopSpawn), spawn(secondTrainer, Point{X: hopSpawn.X + 700})}}
	dp.Teleports[int(gatekeeperNPC)] = list(3, map[int]travel.Teleport{0: std(18000, Point{X: 6000, Y: 7000}), hopIndex: std(1000, hopLanding)})
	if wayBack {
		maker.Spawns = append(maker.Spawns, spawn(backNPC, hopBackGK))
		dp.Teleports[int(backNPC)] = list(2, map[int]travel.Teleport{backIndex: std(1000, hopHome)})
	}
	dp.Spawnlist.Makers = []*datapack.Maker{maker}
	return botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
}

// spawnMap is a travel map with the spawn of NPC npc at at and no gatekeeper.
func spawnMap(npc int32, at Point) *botclient.TravelMap {
	dp := &datapack.Datapack{
		InstantTeleports: travel.InstantTable{},
		NPCs:             map[int32]datapack.NPC{},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "towns", Spawns: []datapack.Spawn{
			{NPCID: npc, Positions: []datapack.Position{{X: at.X, Y: at.Y, Z: at.Z}}},
		}}}},
		Teleports: travel.TeleportTable{},
	}
	return botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
}

// newHopRig is a level 15 mystic at hopHome carrying adena, its trainer across
// the split navigation's wall and none in sight, the trip and spots built over a
// real walker as the kernel's, so that routes, landings and stand points are the
// present brain's. With wayBack the landing has the gatekeeper that sells the
// way home.
func newHopRig(t testing.TB, adena int32, wayBack bool) *rig {
	t.Helper()
	r := newRig(t, 200)
	delete(r.world.Objects, trainerObj)
	r.cfg.Persona = botclient.DefaultPersona()
	r.persona = &r.cfg.Persona
	r.cfg.Travel = hopMap(wayBack)
	r.build.Kit.Trainers = []int32{trainerNPC}
	n := splitNav(t)
	r.world.SetGround(n.Engine)
	r.world.Apply(botclient.StopMove{ObjectID: selfID, Pos: hopHome}, t0)
	r.world.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000060, TemplateID: adenaID, Count: adena}}}, t0)
	r.rebuild(n, func(wk *walk.Walker) (*trip.Trip, *spots.Spots) {
		sp := spots.New(spots.Deps{
			World: r.world, Persona: r.persona, Cfg: r.cfg, Walker: wk, Clock: &fakeClock{now: t0},
			Build: func() facts.Build { return r.build },
		})
		st := status.New(status.Deps{World: r.world, Persona: r.persona, Cfg: r.cfg})
		tp := trip.New(trip.Deps{
			World: r.world, Persona: r.persona, Cfg: r.cfg, Walker: wk, Status: st, Spots: sp,
			Visitor:  errand.NewVisitor(errand.Config{World: r.world, Walker: wk, Cfg: r.cfg, AppearedAt: func() time.Time { return t0 }}),
			Recorder: errand.NewRecorder(r.world, nil, nil),
		})
		return tp, sp
	})
	return r
}

// away is the rig landed at hopLanding on a hop from hopHome, the errand under
// way (a second trainer spawned beside the first): the state hopArrived leaves.
func (r *rig) away() {
	r.t.Helper()
	r.build.Kit.Trainers = []int32{trainerNPC, secondTrainer}
	h := &r.tr.hop
	h.phase, h.landing = hopAway, hopLanding
	h.home, _ = r.tr.locatePlace(hopHome)
	h.place, _ = r.tr.locatePlace(hopLanding)
	r.world.Apply(botclient.StopMove{ObjectID: selfID, Pos: hopLanding}, t0)
	r.tr.since, r.tr.sinceLevel = t0, 15
}

// sendTrip tells the hop's trip a frame went out, as the kernel's sent hook
// does; the trainer's own hooks are the rig's rule.
func (r *rig) sendTrip(a Action, ok bool, now time.Time) {
	if ok && a.Kind() != botclient.ActHold && a.Kind() != 0 {
		r.trip.Sent(a, now)
	}
}
