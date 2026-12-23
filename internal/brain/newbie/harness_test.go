package newbie

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

type Point = botclient.Point

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

const (
	selfID = int32(0x10000001)
	guideA = int32(30598)
	guideB = int32(30599)
	villag = int32(30009)
	objA   = int32(0x20000001)
	objB   = int32(0x20000002)
)

// fakeClock is a botclient.Clock that never fires: a visit sets no timer.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("newbie: a visit sets no timer") }

// rig is a Newbie on a bot standing at the world's origin with no navigation:
// every straight line is open.
type rig struct {
	t     testing.TB
	world *botclient.World
	n     *Newbie
	cfg   *botclient.BrainConfig
	pace  botclient.Pacer
}

// newRig is a level lvl bot with the persona's default window, and the travel
// map travel (nil for none).
func newRig(t testing.TB, lvl int32, travel *botclient.TravelMap) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", Level: lvl, RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP = 100, 100, 100, 100
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	var persona botclient.Persona
	persona.Newbie = botclient.NewbiePolicy{MinLevel: 8, MaxLevel: 24, Guides: []int32{guideA, guideB}, Reach: 3000}
	cfg := &botclient.BrainConfig{Travel: travel}
	wk := walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{})
	n := New(Deps{
		World: w, Persona: &persona, Cfg: cfg,
		Visitor:  errand.NewVisitor(errand.Config{World: w, Walker: wk, Cfg: cfg, AppearedAt: func() time.Time { return t0 }}),
		Recorder: errand.NewRecorder(w, nil, nil),
	})
	return &rig{t: t, world: w, n: n, cfg: cfg, pace: botclient.NewPacer(t0)}
}

// guideAt puts a guide of template npc and object obj in sight at (x, 0).
func (r *rig) guideAt(obj, npc, x int32) {
	r.world.Apply(botclient.NPCInfo{ObjectID: obj, NPCID: npc, Pos: Point{X: x}}, t0)
}

// rule is one decision at now, the frame it wrote told to the errand as the
// kernel's send does.
func (r *rig) rule(now time.Time) (Action, bool) {
	r.t.Helper()
	a, ok := r.n.Rule(now)
	if ok && a.Kind() != botclient.ActHold {
		r.n.Sent(a, now)
	}
	return a, ok
}

// spawnMap is a travel map whose NPC spawns are spawns (one position each).
func spawnMap(spawns map[int32]Point) *botclient.TravelMap {
	var list []datapack.Spawn
	for id, at := range spawns {
		list = append(list, datapack.Spawn{NPCID: id, Positions: []datapack.Position{{X: at.X, Y: at.Y}}})
	}
	return botclient.NewTravelMap(&datapack.Datapack{
		Restarts:  &restart.Table{},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Spawns: list}}},
	}, botclient.SupplyConfig{})
}

// page is the guide obj's first page, with or without the buff link.
func page(obj int32, buff bool) botclient.NpcHtmlMessage {
	html := `<html><body>Newbie Guide:<br><a action="bypass -h Quest NewbieHelper NewbieToken">Token</a>`
	if buff {
		html += `<a action="bypass -h Quest NewbieHelper SupportMagic">Help</a>`
	}
	return botclient.NpcHtmlMessage{ObjectID: obj, HTML: html + `</body></html>`}
}
