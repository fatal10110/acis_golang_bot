package market

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

// The templates and objects of the tests.
const (
	selfID  = int32(0x10000001)
	grocer  = int32(30004)
	seller  = int32(0x10000050) // the owner of the sell store
	buyer   = int32(0x10000060) // the owner of the buy store
	crafter = int32(0x10000070) // the owner of the workshop

	lesser  = int32(1060) // Lesser Healing Potion, sold by the grocer at 103
	greater = int32(1539) // Greater Healing Potion, which no merchant sells
	skinTpl = int32(1867) // animal skin, junk worth 10
	thread  = int32(1868) // thread, junk worth 1
)

// fakeClock is a botclient.Clock that never fires: a visit sets no timer.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer {
	panic("market: a visit sets no timer")
}

// at is the test clock t0 plus d.
func at(d time.Duration) time.Time { return t0.Add(d) }

// datapackOf is a grocer spawned at (5000, 0) that sells the Lesser Healing Potion
// at 103, over the reference prices 300 and 100 of the two potions, and the recipes
// the workshop tests order.
func datapackOf() *datapack.Datapack {
	return &datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{
			Spawns: []datapack.Spawn{{NPCID: grocer, Positions: []datapack.Position{{X: 5000}}}},
		}}},
		NPCs:     map[int32]datapack.NPC{grocer: {Type: "Merchant"}},
		BuyLists: []datapack.BuyList{{ID: 14, NPCID: grocer, Products: []datapack.Product{{ItemID: lesser, Price: 103}}}},
		Items: map[int32]datapack.Item{
			lesser:  {ID: lesser, Price: 100, Weight: 1},
			greater: {ID: greater, Price: 300, Weight: 1},
			skinTpl: {ID: skinTpl, Price: 10, Weight: 1},
			thread:  {ID: thread, Price: 1, Weight: 1},
		},
		Prices:    map[int32]int32{greater: 300, lesser: 100, skinTpl: 10, thread: 1},
		Stackable: map[int32]bool{lesser: true, greater: true, skinTpl: true, thread: true},
	}
}

// rig is a Market on a level 15 bot at the world's origin, no navigation: every
// straight line is open. Its only supply is a trip target of 10 Greater and 50 Lesser
// Healing Potions (SupplyPolicy.Extra), and the shop, the use meter and the pvp under
// it are the real ones; the gear, the multisell, the warehouse, the spots and the
// supply trip are off (nil) unless a test builds them.
type rig struct {
	t       *testing.T
	w       *botclient.World
	p       *botclient.Persona
	cfg     *botclient.BrainConfig
	tm      *botclient.TravelMap
	shop    *shop.Shop
	meter   *usemeter.Meter
	m       *Market
	metrics *botmetrics.Bot
	sent    []Action
	log     bytes.Buffer
}

// newRig is a rig carrying items. mod edits the persona.
func newRig(t *testing.T, mod func(*botclient.Persona), items ...botclient.Item) *rig {
	t.Helper()
	p := botclient.DefaultPersona()
	p.IdleChance, p.AutoShots = 0, false
	p.Potions, p.Supply = nil, botclient.SupplyPolicy{Refill: 25}
	p.Supply.Extra = func(*botclient.World) map[int32]int32 { return map[int32]int32{greater: 10, lesser: 50} }
	p.Shop.Restock = nil
	p.Shop.KeepAdena, p.Gear.KeepAdena = 1000, 1000
	p.Gear.Buy = false
	if mod != nil {
		mod(&p)
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", Level: 15, RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP = 100, 100, 100, 100
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	w.Apply(botclient.ItemList{Items: items}, t0)
	tm := botclient.NewTravelMap(datapackOf(), botclient.DefaultSupplyConfig())
	cfg := &botclient.BrainConfig{Persona: p, Travel: tm}
	r := &rig{t: t, w: w, p: &p, cfg: cfg, tm: tm, metrics: botmetrics.NewRegistry().NewBot()}
	r.meter = usemeter.New(usemeter.Deps{World: w, Persona: r.p, Travel: tm})
	r.shop = shop.New(shop.Deps{World: w, Persona: r.p, Travel: tm, Meter: r.meter})
	r.rebuild()
	return r
}

// rebuild makes the market again from the rig's fields, keeping its hooks off.
func (r *rig) rebuild() {
	wk := walk.New(r.w, &fakeClock{now: t0}, nil, r.metrics, nil, walk.Hooks{})
	r.m = New(Deps{
		World: r.w, Persona: r.p, Cfg: r.cfg,
		Visitor:  errand.NewVisitor(errand.Config{World: r.w, Walker: wk, Cfg: r.cfg, AppearedAt: func() time.Time { return t0 }}),
		Recorder: errand.NewRecorder(r.w, slog.New(slog.NewTextHandler(&r.log, nil)), r.metrics),
		Metrics:  r.metrics,
		Shop:     r.shop, Meter: r.meter, Pvp: (*pvp.Pvp)(nil),
	})
}

// rule is one decision at now, the frame it wrote told to the market as the kernel's
// send does (the hooks "marketSent" and "orderSent").
func (r *rig) rule(now time.Time) (Action, bool) {
	r.t.Helper()
	a, ok := r.m.Rule(now)
	if ok && a.Kind() != botclient.ActHold && a.Kind() != 0 {
		r.sent = append(r.sent, a)
		r.m.Sent(a, now)
		r.m.OrderSent(a, now)
	}
	return a, ok
}

// store puts a player's store of type typ at (x, 0).
func (r *rig) store(id, x int32, typ uint8) {
	r.w.Apply(botclient.CharInfo{ObjectID: id, Name: "player", Pos: Point{X: x}, StoreType: typ}, t0)
}

// target selects obj, as the server's MyTargetSelected does.
func (r *rig) target(obj int32, now time.Time) {
	r.w.Apply(botclient.MyTargetSelected{ObjectID: obj}, now)
}

// adena is the adena stack.
func adena(n int32) botclient.Item { return botclient.Item{ObjectID: 1, TemplateID: adenaID, Count: n} }

// potions is n Lesser Healing Potions carried.
func potions(n int32) botclient.Item {
	return botclient.Item{ObjectID: 200, TemplateID: lesser, Count: n, SubCategory: 5}
}

// listOf is the sell store window of owner's rows, for money adena.
func listOf(owner, money int32, items ...botclient.StoreItem) botclient.PrivateStoreListSell {
	return botclient.PrivateStoreListSell{OwnerID: owner, BuyerAdena: money, Items: items}
}

// greaterRow is a row of the Greater Healing Potion.
func greaterRow(obj, count, price, ref int32) botclient.StoreItem {
	return botclient.StoreItem{ObjectID: obj, TemplateID: greater, Count: count, Price: price, ReferencePrice: ref}
}

// lesserRow is a row of the Lesser Healing Potion, reference price 100.
func lesserRow(obj, count, price int32) botclient.StoreItem {
	return botclient.StoreItem{ObjectID: obj, TemplateID: lesser, Count: count, Price: price, ReferencePrice: 100}
}

// buyPayload is the purchase request of rows from owner.
func buyPayload(owner int32, rows ...botwire.StoreRow) []byte {
	return botwire.EncodeRequestPrivateStoreBuy(owner, rows)
}

// kinds is the kinds of the frames the rig sent, in order.
func (r *rig) kinds() []botclient.ActionKind {
	out := make([]botclient.ActionKind, len(r.sent))
	for i, a := range r.sent {
		out[i] = a.Kind()
	}
	return out
}

// want is a want of tier t.
func want(t needs.Tier, item, count int32) needs.Want {
	return needs.Want{Row: needs.Row{Item: item, Count: count}, Tier: t}
}

// gaveUp is the give-ups recorded so far, each as "step=... reason=...".
func (r *rig) gaveUp() []string {
	var out []string
	for _, l := range strings.Split(r.log.String(), "\n") {
		if !strings.Contains(l, "errand: gave up") {
			continue
		}
		var step, why string
		for _, f := range strings.Fields(l) {
			switch {
			case strings.HasPrefix(f, "step="):
				step = f
			case strings.HasPrefix(f, "reason="):
				why = f
			}
		}
		out = append(out, step+" "+why)
	}
	return out
}
