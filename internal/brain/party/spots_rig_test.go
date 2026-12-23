package party

import (
	"bytes"
	"log/slog"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang/shared/model/travel"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/death"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partybuffer"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The spot side's rig: the party as the kernel builds it over a real orders, spots,
// death, status, trip and walker, a bot of its own level at its own place, a travel
// map of the test's gatekeepers and the spots of its registry. The brain's goroutine
// is the test's.

// The cast of the spot side's tests.
const (
	leadID   = int32(0x100000c1)
	spMateID = int32(0x100000c2)
	gkNear   = int32(30006)
	gkFar    = int32(30059)
	adenaTpl = int32(57)
)

// Places of the stranding tests: the near town farms (a spot of the bot's level lies
// within Wander of it), the far town does not.
const (
	nearTownX = 4000
	farTownX  = 40000
)

// gate is a gatekeeper of the test travel map, taking the bot to each destination at
// its price; index is its place in the list.
type gate struct {
	npc   int32
	at    Point
	dests []gdest
}

type gdest struct {
	index int
	at    Point
	price int32
}

// mapOf is the travel map of gs, with the restart points of restarts when not nil.
func mapOf(restarts *restart.Table, gs ...gate) *botclient.TravelMap {
	return mapWith(restarts, nil, nil, gs...)
}

// mapWith is mapOf with the class templates and skills of a leader's members.
func mapWith(restarts *restart.Table, classes map[int32]datapack.Class, skills map[datapack.SkillRef]datapack.Skill, gs ...gate) *botclient.TravelMap {
	return mapData(restarts, classes, skills, nil, gs...)
}

// mapData is mapWith with edit, when set, run on the datapack before the map is built from it.
func mapData(restarts *restart.Table, classes map[int32]datapack.Class, skills map[datapack.SkillRef]datapack.Skill, edit func(*datapack.Datapack), gs ...gate) *botclient.TravelMap {
	dp := &datapack.Datapack{
		Classes: classes, Skills: skills,
		NPCs: map[int32]datapack.NPC{}, Spawnlist: &datapack.Spawnlist{}, Teleports: travel.TeleportTable{}, Restarts: restarts,
		InstantTeleports: travel.InstantTable{},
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
	if edit != nil {
		edit(dp)
	}
	return botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
}

// strandGates are the gatekeepers of the stranding tests: the near town's takes the
// bot to the far town for 900, the far town's back for back; a negative back leaves
// the far town no way back (its gatekeeper takes the bot to no town).
func strandGates(back int32) []gate {
	gs := []gate{
		{npc: gkNear, at: Point{X: nearTownX}, dests: []gdest{{index: 0, at: Point{X: farTownX + 50}, price: 900}}},
		{npc: gkFar, at: Point{X: farTownX}, dests: []gdest{{index: 0, at: Point{X: nearTownX + 50}, price: back}}},
	}
	if back < 0 {
		gs[1].dests = []gdest{{index: 0, at: Point{X: -500000}, price: 1}}
	}
	return gs
}

// spotAt is a spot centred at (x, y) for levels lo to hi.
func spotAt(name string, x, y int32, lo, hi int) datapack.Spot {
	return datapack.Spot{Maker: name, Center: datapack.Point{X: x, Y: y}, MinLevel: lo, MaxLevel: hi, MaximumNPCs: 9}
}

// srig is the spot side's rig.
type srig struct {
	t     *testing.T
	w     *botclient.World
	cfg   *botclient.BrainConfig
	st    *status.Status
	wk    *walk.Walker
	sp    *spots.Spots
	tr    *trip.Trip
	o     *orders.Orders
	cb    *combat.Combat
	pb    *partybuffer.PartyBuffer
	d     *death.Death
	p     *Party
	arena bool
	build kit.BuildCache
	clock *fakeClock
	// logs are the bot's records, at DEBUG.
	logs bytes.Buffer
}

// newSRig is a level lvl bot at the origin carrying adena, with the travel map tm and
// the spot registry of sps, on the navigation nv (nil: none).
func newSRig(t *testing.T, lvl int32, adena int32, tm *botclient.TravelMap, nv *botclient.Nav, sps ...datapack.Spot) *srig {
	t.Helper()
	return newSRigWith(t, spots.Hooks{}, lvl, adena, tm, nv, sps...)
}

// newSRigWith is newSRig with the hooks the spots below the party have set.
func newSRigWith(t *testing.T, sh spots.Hooks, lvl int32, adena int32, tm *botclient.TravelMap, nv *botclient.Nav, sps ...datapack.Spot) *srig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "Bot"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "Bot", RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Self.Level = lvl
	if nv != nil {
		w.SetGround(nv.Engine)
	}
	w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{}}, t0)
	if adena > 0 {
		w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000060, TemplateID: adenaTpl, Count: adena}}}, t0)
	}
	cfg := &botclient.BrainConfig{Persona: botclient.DefaultPersona(), Travel: tm, Nav: nv}
	cfg.AttachLink()
	cfg.SetChat(botclient.NewChatLog())
	cfg.PartyClaims = botclient.NewPartyClaims()
	if sps != nil {
		cfg.Spots = botclient.NewSpotRegistry(sps, 1)
	}
	pr := &cfg.Persona
	pr.IdleChance, pr.Newbie.MaxLevel = 0, 0
	pr.Spots.MaxTravel, pr.Spots.Wander = 2000, 3000
	r := &srig{t: t, w: w, cfg: cfg, clock: &fakeClock{now: t0}}
	stand := func(time.Time) botclient.Action {
		var a botclient.Action
		a.SetKind(botclient.ActSitStand)
		return a
	}
	r.st = status.New(status.Deps{World: w, Persona: pr, Cfg: cfg})
	r.wk = walk.New(w, r.clock, nil, botmetrics.NewRegistry().NewBot(), nv, walk.Hooks{Stand: stand})
	buildFact := func() facts.Build { return r.build.Get(w.Self.ClassID, w.Self.Level, pr, cfg) }
	r.sp = spots.New(spots.Deps{World: w, Persona: pr, Cfg: cfg, Walker: r.wk, Clock: r.clock, Build: buildFact, Hooks: sh})
	r.tr = trip.New(trip.Deps{
		World: w, Persona: pr, Cfg: cfg, Walker: r.wk, Status: r.st, Spots: r.sp,
		Visitor: errand.NewVisitor(errand.Config{
			World: w, Walker: r.wk, Cfg: cfg, Stand: stand, AppearedAt: func() time.Time { return t0 },
		}),
		Recorder: errand.NewRecorder(w, nil, nil),
	})
	r.d = death.New(death.Deps{World: w, Persona: pr, Cfg: cfg})
	r.o = orders.New(orders.Deps{World: w, Persona: pr, Cfg: cfg, Allow: func(botclient.Action, time.Time) bool { return true }})
	sit := &kit.SitStand{}
	r.cb = combat.New(combat.Deps{World: w, Persona: pr, Travel: tm, Build: buildFact, Walker: r.wk, Stand: sit})
	r.pb = partybuffer.New(partybuffer.Deps{World: w, Persona: pr, Cfg: cfg, Build: buildFact, Combat: r.cb, Orders: r.o, Walker: r.wk, Stand: sit})
	r.p = New(Deps{
		World: w, Persona: pr, Cfg: cfg, Orders: r.o, Spots: r.sp, Death: r.d, Trip: r.tr,
		FollowDeps: FollowDeps{
			Walker: r.wk, Build: buildFact, Combat: r.cb, PartyBuffer: r.pb, Stand: sit,
			Log: slog.New(slog.NewTextHandler(&r.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		},
	})
	r.p.Hooks().ArenaTrip = func() bool { return r.arena }
	return r
}

// window gives the bot a party window of the leader with the members rows, and a row
// of the report of each member at its place.
func (r *srig) window(leader int32, rows ...botclient.PartyMember) {
	r.t.Helper()
	m := botclient.PartySmallWindowAll{LeaderID: leader, Loot: byTurn}
	m.Members = append(m.Members, rows...)
	r.w.Apply(m, t0)
}

// report is the party window's report of member id at at.
func (r *srig) report(id int32, pos Point, now time.Time) {
	r.w.Apply(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: id, Pos: pos}}}, now)
}

// row is a party member row.
func row(id int32, name string, level int32) botclient.PartyMember {
	return botclient.PartyMember{ObjectID: id, Name: name, Level: level, HP: 100, MaxHP: 100}
}
