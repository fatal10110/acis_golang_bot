package valuables

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	selfID   = int32(0x10000001)
	buyerID  = int32(0x10000007)
	keeperID = int32(0x20000021)
	keeperTp = int32(30001)
	rolfeTp  = int32(30002)
	sword    = int32(7001)
	wand     = int32(7002)
	trinket  = int32(7003)
	adenaTp  = int32(57)

	swordObj  = int32(0x30000001)
	swordObj2 = int32(0x30000002)
	wandObj   = int32(0x30000003)
)

// fakeClock is a botclient.Clock that never fires: the walks and visits set no timer here.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer {
	panic("valuables: no timer is set")
}

// rig is a merchant at the world's origin, in a registry town and a restart region, holding a
// valuable sword, with a keeper 300 east. The reference prices: the sword 136000 (valuable), the
// wand 90000 (valuable), the trinket 5000 (under the price floor).
type rig struct {
	t       testing.TB
	world   *botclient.World
	persona *botclient.Persona
	cfg     *botclient.BrainConfig
	book    *botclient.Valuables
	wh      *warehouse.Warehouse
	v       *Valuables
	reg     *botmetrics.Registry

	keeps, wears map[int32]bool
	hold         map[int32]botclient.Hold
	followed     int32
	active       map[string]bool
	gate         bool
}

func newRig(t testing.TB, items ...botclient.Item) *rig {
	t.Helper()
	wd, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "Merchant"}, t0)
	wd.Apply(botclient.UserInfo{ObjectID: selfID, Name: "Merchant", Level: 40, RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	wd.Self.HP, wd.Self.MaxHP, wd.Self.MP, wd.Self.MaxMP = 100, 100, 100, 100
	wd.Self.Load, wd.Self.MaxLoad = 1000, 100000
	wd.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	wd.Apply(botclient.ItemList{Items: items}, t0)
	persona := botclient.DefaultPersona()
	persona.Valuables = botclient.DefaultValuablePolicy()
	persona.Valuables.Budget = 400000
	travel := botclient.NewTravelMap(&datapack.Datapack{
		NPCs: map[int32]datapack.NPC{
			keeperTp: {ID: keeperTp, Type: "WarehouseKeeper"}, rolfeTp: {ID: rolfeTp, Type: "WarehouseKeeper"},
		},
		Items:    map[int32]datapack.Item{sword: {ID: sword}, wand: {ID: wand}, trinket: {ID: trinket}},
		Prices:   map[int32]int32{sword: 136000, wand: 120000, trinket: 5000},
		Names:    map[int32]string{sword: "Sword of Watershadow", wand: "Wand of Wonder"},
		Restarts: &restart.Table{Points: []restart.Point{{MapRegions: []location.Point{{X: 20, Y: 18}}}}},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Spawns: []datapack.Spawn{
			{NPCID: keeperTp, Positions: []datapack.Position{{X: 300}}},
			{NPCID: rolfeTp, Positions: []datapack.Position{{X: 500}}},
		}}}},
	}, botclient.SupplyConfig{})
	cfg := &botclient.BrainConfig{
		Travel: travel, Persona: persona,
		Stores: botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150),
		Ads:    botclient.NewAdBoard(botclient.DefaultAdRegionGap, botclient.DefaultAdProcessPerHour),
	}
	reg := botmetrics.NewRegistry()
	metrics := reg.NewBot()
	cfg.Metrics = metrics
	r := &rig{
		t: t, world: wd, persona: &cfg.Persona, cfg: cfg, book: botclient.NewValuables(), reg: reg,
		keeps: map[int32]bool{}, wears: map[int32]bool{}, hold: map[int32]botclient.Hold{}, active: map[string]bool{}, gate: true,
	}
	wk := walk.New(wd, &fakeClock{now: t0}, nil, metrics, nil, walk.Hooks{})
	r.wh = warehouse.New(warehouse.Deps{
		World: wd, Persona: r.persona, Cfg: cfg,
		Visitor:  errand.NewVisitor(errand.Config{World: wd, Walker: wk, Cfg: cfg, AppearedAt: func() time.Time { return t0 }}),
		Recorder: errand.NewRecorder(wd, nil, nil),
	})
	r.v = New(Deps{
		World: wd, Persona: r.persona, Cfg: cfg, Book: r.book, Walker: wk, Warehouse: r.wh, Metrics: metrics,
		Gate:     func(time.Time) bool { return r.gate },
		KeepPass: func() func(int32) bool { return func(id int32) bool { return r.keeps[id] } },
		OwnHold:  func(it Item) Hold { return r.hold[it.TemplateID] },
		Wears:    func(it Item) bool { return r.wears[it.TemplateID] },
		Followed: func() int32 { return r.followed },
		Errand:   func(name string) bool { return r.active[name] },
	})
	r.v.Wire()
	r.wh.Hooks().MarkDeposited = r.book.MarkDeposited
	return r
}

// item is a carried item of template id with object id obj.
func item(obj, id int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: id, Count: 1}
}

// keeperAt puts the keeper in sight at (x, 0).
func (r *rig) keeperAt(x int32) {
	r.world.Apply(botclient.NPCInfo{ObjectID: keeperID, NPCID: keeperTp, Pos: Point{X: x}}, t0)
}

// buyerAt puts a player in sight at (x, 0).
func (r *rig) buyerAt(x int32) {
	r.world.Apply(botclient.CharInfo{ObjectID: buyerID, Name: "Buyer", Pos: Point{X: x}}, t0)
}

// swordKey is the ledger key of the sword.
func swordKey() Key { return botclient.NewValuableKey(sword, 0) }

// at is t0 and d.
func at(d time.Duration) time.Time { return t0.Add(d) }
