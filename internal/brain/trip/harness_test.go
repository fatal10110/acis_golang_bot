package trip

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall
// clock.
var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID   = int32(0x10000001)
	keeper   = int32(0x20000020)
	gatekeep = int32(30006)
	adenaID  = int32(57)
	// listIndex is the destination the test gatekeeper's list links.
	listIndex = 2
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("trip: no timer") }

// rig is a Trip as the kernel builds it: a world at t0 with a bot standing by a
// gatekeeper, a persona with the default travel policy, a travel map of two
// towns and the hooks a test sets before it takes the value.
type rig struct {
	t   *testing.T
	w   *botclient.World
	p   *botclient.Persona
	cfg *botclient.BrainConfig
	st  *status.Status
	tr  *Trip
	// nav is the navigation the walker walks on (nil: none), wk the walker and
	// sp the spots below the trip, which take builds when the rig holds a spot
	// registry (plan_rig_test.go).
	nav   *botclient.Nav
	wk    *walk.Walker
	sp    *spots.Spots
	build kit.BuildCache
}

// townsMap has a gatekeeper at x 2000 whose list holds a destination index
// listIndex at x 90000 for 1000 adena, and a second town's gatekeeper at x
// 90000, so the map holds two towns.
func townsMap() *botclient.TravelMap {
	spawn := func(id int32, x int32) datapack.Spawn {
		return datapack.Spawn{NPCID: id, Positions: []datapack.Position{{X: x}}}
	}
	dp := &datapack.Datapack{
		NPCs: map[int32]datapack.NPC{
			gatekeep: {ID: gatekeep, Type: "Gatekeeper"},
			30059:    {ID: 30059, Type: "Gatekeeper"},
		},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "towns", Spawns: []datapack.Spawn{spawn(gatekeep, 2000), spawn(30059, 90000)}}}},
		Teleports: travel.TeleportTable{
			int(gatekeep): {
				{Kind: travel.KindStandard, PriceID: 57, PriceCount: 5000, Location: location.Location{X: 500000}},
				{Kind: travel.KindStandard, PriceID: 57, PriceCount: 5000, Location: location.Location{X: 600000}},
				{Kind: travel.KindStandard, PriceID: 57, PriceCount: 1000, Location: location.Location{X: 90100}},
			},
			30059: {{Kind: travel.KindStandard, PriceID: 57, PriceCount: 800, Location: location.Location{X: 2100}}},
		},
	}
	return botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
}

// newRig is a level 20 bot at x 1900 carrying adena, with the travel map and no
// spot registry. The trip is built on first use (take), so a test sets its
// hooks first.
func newRig(t *testing.T, adena int32) *rig {
	t.Helper()
	p := botclient.DefaultPersona()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "Bot"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "Bot", RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	w.Self.Level = 20
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 1900}, Fast: true}, t0)
	if adena > 0 {
		w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000060, TemplateID: adenaID, Count: adena}}}, t0)
	}
	cfg := &botclient.BrainConfig{Persona: p, Travel: townsMap()}
	r := &rig{t: t, w: w, cfg: cfg, p: &cfg.Persona}
	r.st = status.New(status.Deps{World: w, Persona: r.p, Cfg: cfg})
	return r
}

// take is the trip of the rig, built on the first call.
func (r *rig) take() *Trip {
	if r.tr != nil {
		return r.tr
	}
	stand := func(time.Time) Action {
		var a Action
		a.SetKind(botclient.ActSitStand)
		return a
	}
	wk := walk.New(r.w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), r.nav, walk.Hooks{Stand: stand})
	r.wk = wk
	if r.cfg.Spots != nil {
		r.sp = spots.New(spots.Deps{
			World: r.w, Persona: r.p, Cfg: r.cfg, Walker: wk, Clock: &fakeClock{now: t0},
			Build: func() facts.Build { return r.build.Get(r.w.Self.ClassID, r.w.Self.Level, r.p, r.cfg) },
		})
	}
	r.tr = New(Deps{
		World: r.w, Persona: r.p, Cfg: r.cfg, Walker: wk, Status: r.st, Spots: r.sp,
		Visitor: errand.NewVisitor(errand.Config{
			World: r.w, Walker: wk, Cfg: r.cfg, Stand: stand, AppearedAt: func() time.Time { return t0 },
		}),
		Recorder: errand.NewRecorder(r.w, nil, nil),
	})
	return r.tr
}

// page is the page the gatekeeper's NPC sends: its links as bypass commands.
func (r *rig) page(now time.Time, cmds ...string) {
	html := "<html><body>"
	for _, c := range cmds {
		html += `<a action="bypass -h ` + c + `">x</a><br>`
	}
	r.w.Apply(botclient.NpcHtmlMessage{ObjectID: keeper, HTML: html + "</body></html>"}, now)
}

// keeperInSight puts the gatekeeper's NPC next to the bot.
func (r *rig) keeperInSight() {
	r.w.Apply(botclient.NPCInfo{ObjectID: keeper, NPCID: gatekeep, Pos: botclient.Point{X: 2000}}, t0)
}

// send tells the trip a packet of the bot's went out at now, as the kernel's
// sent hook does.
func send(tr *Trip, a Action, now time.Time) { tr.Sent(a, now) }

// zeroNav is the place of a bot with no navigation under it.
func zeroNav() walk.NavPoint { return walk.NavPoint{} }
