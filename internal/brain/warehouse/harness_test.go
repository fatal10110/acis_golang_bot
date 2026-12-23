package warehouse

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

const (
	selfID  = int32(0x10000001)
	keeperA = int32(30001)
	keeperB = int32(30002)
	villag  = int32(30009)
	grocer  = int32(30100)
	// scroll is the Scroll of Escape, which the grocer sells.
	scroll = int32(736)
	objA   = int32(0x20000001)
	objB   = int32(0x20000002)

	skins  = int32(1867)
	ore    = int32(1864)
	adena  = int32(57)
	object = int32(0x30000000)
)

// fakeClock is a botclient.Clock that never fires: a visit sets no timer.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer {
	panic("warehouse: a visit sets no timer")
}

// rig is a Warehouse on a bot standing at the world's origin with no navigation:
// every straight line is open. The travel map has the keepers keeperA at (500, 0)
// and keeperB at (2000, 0), and the weights of ore (10) and skins (50).
type rig struct {
	t       testing.TB
	world   *botclient.World
	w       *Warehouse
	persona *botclient.Persona
	cfg     *botclient.BrainConfig
	told    []Source
}

// newRig is a level 40 bot of clan 77 carrying items, the load 70000 of 100000.
func newRig(t testing.TB, items ...botclient.Item) *rig {
	t.Helper()
	wd, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	wd.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", Level: 40, ClanID: 77, RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	wd.Self.HP, wd.Self.MaxHP, wd.Self.MP, wd.Self.MaxMP = 100, 100, 100, 100
	wd.Self.Load, wd.Self.MaxLoad = 70000, 100000
	wd.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	wd.Apply(botclient.ItemList{Items: items}, t0)
	var persona botclient.Persona
	persona.Warehouse.Reach = 8000
	cfg := &botclient.BrainConfig{Travel: keeperMap(map[int32]Point{keeperA: {X: 500}, keeperB: {X: 2000}})}
	wk := walk.New(wd, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{})
	r := &rig{t: t, world: wd, persona: &persona, cfg: cfg}
	r.w = New(Deps{
		World: wd, Persona: &persona, Cfg: cfg,
		Visitor:  errand.NewVisitor(errand.Config{World: wd, Walker: wk, Cfg: cfg, AppearedAt: func() time.Time { return t0 }}),
		Recorder: errand.NewRecorder(wd, nil, nil),
		Unlinked: func(s Source, _ time.Time) { r.told = append(r.told, s) },
	})
	return r
}

// keeperMap is a travel map whose warehouse keepers stand at spawns, with the
// weights of ore and skins.
func keeperMap(spawns map[int32]Point) *botclient.TravelMap {
	npcs := map[int32]datapack.NPC{villag: {ID: villag, Type: "Folk"}, grocer: {ID: grocer, Type: "Merchant"}}
	list := []datapack.Spawn{{NPCID: grocer, Positions: []datapack.Position{{X: 1000}}}}
	for id, at := range spawns {
		npcs[id] = datapack.NPC{ID: id, Type: "WarehouseKeeper"}
		list = append(list, datapack.Spawn{NPCID: id, Positions: []datapack.Position{{X: at.X, Y: at.Y}}})
	}
	return botclient.NewTravelMap(&datapack.Datapack{
		NPCs:      npcs,
		Items:     map[int32]datapack.Item{ore: {ID: ore, Weight: 10}, skins: {ID: skins, Weight: 50}, scroll: {ID: scroll, Weight: 5}},
		BuyLists:  []datapack.BuyList{{ID: 1, NPCID: grocer, Products: []datapack.Product{{ItemID: scroll, Price: 400}}}},
		Restarts:  &restart.Table{},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Spawns: list}}},
	}, botclient.SupplyConfig{})
}

// shop is a shop on the rig's world, persona and travel map, with nothing above it.
func (r *rig) shop() *shop.Shop {
	return shop.New(shop.Deps{World: r.world, Persona: r.persona, Travel: r.cfg.Travel})
}

// keeperAt puts a keeper of template npc and object obj in sight at (x, 0).
func (r *rig) keeperAt(obj, npc, x int32) {
	r.world.Apply(botclient.NPCInfo{ObjectID: obj, NPCID: npc, Pos: Point{X: x}}, t0)
}

// item is a stack of template id and count, with object id obj.
func item(obj, id, count int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: id, Count: count}
}

// rule is one decision at now, the frame it wrote told to the errand as the
// kernel's send does.
func (r *rig) rule(now time.Time) (Action, bool) {
	r.t.Helper()
	a, ok := r.w.Rule(now)
	if ok && a.Kind() != botclient.ActHold {
		r.w.Sent(a, now)
	}
	return a, ok
}

// page is keeper obj's page with the links cmds.
func page(obj int32, cmds ...string) botclient.NpcHtmlMessage {
	html := `<html><body>Warehouse:<br>`
	for _, c := range cmds {
		html += `<a action="bypass -h npc_` + itoa(obj) + `_` + c + `">link</a><br>`
	}
	return botclient.NpcHtmlMessage{ObjectID: obj, HTML: html + `</body></html>`}
}

func itoa(n int32) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}
