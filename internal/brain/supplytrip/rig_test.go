package supplytrip

import (
	"bytes"
	"log/slog"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/death"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The geometry of the gatekeeper tests, on the split navigation (nav_fixture_test.go):
// the farmer stands at gateFrom, the town nearest it, eastTown, lies across the wall,
// so only a gatekeeper takes it there; the first gatekeeper stands at x 2000 on its
// side, its destination 2 lands at travelDest within townArrive of eastTown, and
// farTown is a third town. The present brain's supplytrip_gatekeeper_test.go uses the
// same.
var (
	gateFrom = Point{X: 6000}
	eastTown = Point{X: 9500}
	farTown  = Point{X: 16000, Y: 8000}
)

const travelDest = 9000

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

// mapOf is the travel map of the gatekeepers gs, built as the datapack's: the list of
// each holds a clan hall function (which the page does not show) where no destination
// is, so an index is its place in the whole list.
func mapOf(gs ...gate) *botclient.TravelMap { return mapWithZones(nil, gs...) }

// mapWithZones is mapOf with the town zones zs of the datapack.
func mapWithZones(zs []datapack.Zone, gs ...gate) *botclient.TravelMap {
	dp := &datapack.Datapack{
		Zones:            datapack.Zones{Towns: zs},
		InstantTeleports: travel.InstantTable{},
		NPCs:             map[int32]datapack.NPC{},
		Spawnlist:        &datapack.Spawnlist{},
		Teleports:        travel.TeleportTable{},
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
	dp.Spawnlist.Makers = []*datapack.Maker{maker}
	return botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
}

// townGates are the gatekeepers of the gatekeeper tests: gatekeeper 0 at x 2000 with
// destination 2 at travelDest for 1000 adena, 1 in eastTown and 2 in farTown with a way back
// to the first (a gatekeeper with no list is no town of the travel map).
func townGates() []gate {
	return []gate{
		{npc: 30006, at: Point{X: 2000}, dests: []dest{{index: 2, at: Point{X: travelDest}, price: 1000}}},
		{npc: 30059, at: eastTown, dests: []dest{{index: 0, at: Point{X: 2100}, price: 800}}},
		{npc: 30060, at: farTown, dests: []dest{{index: 0, at: Point{X: 2100}, price: 700}}},
	}
}

// spotAt is a spot centred at (x, y) whose monsters span levels lo-hi, with a cap of
// max NPCs.
func spotAt(name string, x, y int32, lo, hi, max int) datapack.Spot {
	return datapack.Spot{Maker: name, Center: datapack.Point{X: x, Y: y}, MinLevel: lo, MaxLevel: hi, MaximumNPCs: max}
}

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("supplytrip: no timer") }

// env is a supply trip over the real packages below it, as the kernel builds them: a
// walker, the spots, the status, the trip and the leader watch, on a world at t0.
type env struct {
	t    *testing.T
	w    *botclient.World
	p    *botclient.Persona
	cfg  *botclient.BrainConfig
	wk   *walk.Walker
	sp   *spots.Spots
	tr   *trip.Trip
	d    *death.Death
	s    *SupplyTrip
	logs *bytes.Buffer
	nav  *botclient.Nav
}

// newEnv is a level 5 bot carrying adena adena (none when 0), with the travel map of
// gs (none when nil), the spot registry of sps (none when empty) and the navigation
// nv (none when nil), standing at at. The persona is the default's, with no
// Scroll of Escape in the bag.
func newEnv(t *testing.T, adena int32, at Point, gs []gate, nv *botclient.Nav, sps ...datapack.Spot) *env {
	t.Helper()
	p := botclient.DefaultPersona()
	p.IdleChance = 0
	p.Newbie.MaxLevel = 0
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "Bot"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "Bot", RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	w.Self.Level = 5
	if nv != nil {
		w.SetGround(nv.Engine)
		w.Apply(botclient.StopMove{ObjectID: selfID, Pos: at}, t0)
	} else {
		w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: at, Fast: true}, t0)
	}
	if adena > 0 {
		w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000060, TemplateID: adenaID, Count: adena}}}, t0)
	}
	cfg := &botclient.BrainConfig{Persona: p}
	if gs != nil {
		cfg.Travel = mapOf(gs...)
	}
	if len(sps) > 0 {
		cfg.Spots = botclient.NewSpotRegistry(sps, 1)
	}
	cfg.AttachLink()
	e := &env{t: t, w: w, p: &cfg.Persona, cfg: cfg, logs: &bytes.Buffer{}, nav: nv}
	stand := func(time.Time) botclient.Action {
		var a botclient.Action
		a.SetKind(botclient.ActSitStand)
		return a
	}
	st := status.New(status.Deps{World: w, Persona: e.p, Cfg: cfg})
	e.wk = walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nv, walk.Hooks{Stand: stand})
	var build kit.BuildCache
	e.sp = spots.New(spots.Deps{
		World: w, Persona: e.p, Cfg: cfg, Walker: e.wk, Clock: &fakeClock{now: t0},
		Build: func() facts.Build { return build.Get(w.Self.ClassID, w.Self.Level, e.p, cfg) },
	})
	rec := errand.NewRecorder(w, slog.New(slog.NewTextHandler(e.logs, nil)), nil)
	e.tr = trip.New(trip.Deps{
		World: w, Persona: e.p, Cfg: cfg, Walker: e.wk, Status: st, Spots: e.sp,
		Visitor: errand.NewVisitor(errand.Config{
			World: w, Walker: e.wk, Cfg: cfg, Stand: stand, AppearedAt: func() time.Time { return t0 },
		}),
		Recorder: rec,
	})
	e.d = death.New(death.Deps{
		World: w, Persona: e.p, Cfg: cfg, Build: func() facts.Build { return build.Get(w.Self.ClassID, w.Self.Level, e.p, cfg) },
		Stand: &kit.SitStand{},
	})
	e.s = New(Deps{
		World: w, Persona: e.p, Cfg: cfg, Walker: e.wk, Spots: e.sp, Status: st, Trip: e.tr, Death: e.d,
		Recorder: rec, Stand: stand,
	})
	h := e.tr.Hooks()
	h.SupplyCause, h.SupplyWalk, h.SetGoal, h.SetWalk = e.s.TripCause, e.s.Walks, e.s.SetGoal, e.s.SetWalk
	return e
}

// gaveUp reports whether the recorder noted a give-up at step with reason why.
func (e *env) gaveUp(step errand.Step, why errand.Reason) bool {
	return bytes.Contains(e.logs.Bytes(), []byte("step="+step.String()+" reason="+why.String()))
}

// started puts the supply trip under way at t0, as Rule does for a cause, with the
// spot released.
func (e *env) started(cause Cause) {
	e.s.since, e.s.cause = t0, cause
}
