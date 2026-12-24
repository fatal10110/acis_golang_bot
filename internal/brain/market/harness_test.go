package market

import (
	"bytes"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

// The templates and objects of the tests.
const (
	selfID    = int32(0x10000001)
	grocer    = int32(30004)
	seller    = int32(0x10000050) // the owner of the sell store
	buyer     = int32(0x10000060) // the owner of the buy store
	crafter   = int32(0x10000070) // the owner of the workshop
	keeper    = int32(30100)      // a warehouse keeper
	keeperObj = int32(0x20000001) // the keeper in sight

	lesser  = int32(1060) // Lesser Healing Potion, sold by the grocer at 103
	greater = int32(1539) // Greater Healing Potion, which no merchant sells
	skinTpl = int32(1867) // animal skin, junk worth 10
	thread  = int32(1868) // thread, junk worth 1
	shirt   = int32(3)    // a chest piece the grocer sells at 2430
	legs    = int32(6)    // a legs piece no merchant sells

	// The workshop chain of the order tests: recipe chainLow makes the intermediate
	// chainA from two chainX, chainMid makes chainB from a chainA and a chainY, and
	// chainTop the shirt from a chainB and a chainZ.
	chainLow int32 = 9001
	chainMid int32 = 9002
	chainTop int32 = 9003
	chainX   int32 = 7001
	chainA   int32 = 7002
	chainY   int32 = 7003
	chainB   int32 = 7004
	chainZ   int32 = 7005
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
			Spawns: []datapack.Spawn{{NPCID: grocer, Positions: []datapack.Position{{X: 5000}}}, {NPCID: keeper, Positions: []datapack.Position{{X: 100}}}},
		}}},
		NPCs:     map[int32]datapack.NPC{grocer: {Type: "Merchant"}, keeper: {Type: "WarehouseKeeper"}},
		BuyLists: []datapack.BuyList{{ID: 14, NPCID: grocer, Products: []datapack.Product{{ItemID: lesser, Price: 103}, {ItemID: shirt, Price: 2430}, {ItemID: chainX, Price: 100}}}},
		Items: map[int32]datapack.Item{
			lesser:  {ID: lesser, Price: 100, Weight: 1},
			greater: {ID: greater, Price: 300, Weight: 1},
			skinTpl: {ID: skinTpl, Price: 10, Weight: 1},
			thread:  {ID: thread, Price: 1, Weight: 1},
			legs:    {ID: legs, Type: "Armor", BodyPart: "legs", Kind: "LIGHT", Price: 5000, Weight: 1},
			shirt:   {ID: shirt, Type: "Armor", BodyPart: "chest", Kind: "LIGHT", Price: 2430, Weight: 1},
		},
		Prices: map[int32]int32{greater: 300, lesser: 100, skinTpl: 10, thread: 1, shirt: 2430, legs: 5000, chainX: 100, chainA: 300, chainY: 200, chainB: 600, chainZ: 400},
		Recipes: map[int32]datapack.Recipe{
			chainLow: {ID: chainLow, Level: 1, MPCost: 10, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: chainX, Count: 2}}, Product: datapack.Ingredient{ItemID: chainA, Count: 1}},
			chainMid: {ID: chainMid, Level: 1, MPCost: 20, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: chainA, Count: 1}, {ItemID: chainY, Count: 1}}, Product: datapack.Ingredient{ItemID: chainB, Count: 1}},
			chainTop: {ID: chainTop, Level: 2, MPCost: 50, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: chainB, Count: 1}, {ItemID: chainZ, Count: 1}}, Product: datapack.Ingredient{ItemID: shirt, Count: 1}},
		},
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
	reg     *botmetrics.Registry
	metrics *botmetrics.Bot
	gear    *gear.Gear
	// shield is set by a test whose gear class wears a shield (useGear).
	shield bool
	wh     *warehouse.Warehouse
	sent   []Action
	log    bytes.Buffer
}

// newRig is a rig carrying items. mod edits the persona.
func newRig(t *testing.T, mod func(*botclient.Persona), items ...botclient.Item) *rig {
	t.Helper()
	return newRigDP(t, datapackOf(), mod, items...)
}

// newRigDP is newRig over datapack dp, which a test edits from datapackOf's.
func newRigDP(t *testing.T, dp *datapack.Datapack, mod func(*botclient.Persona), items ...botclient.Item) *rig {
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
	tm := botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	cfg := &botclient.BrainConfig{Persona: p, Travel: tm}
	reg := botmetrics.NewRegistry()
	r := &rig{t: t, w: w, p: &p, cfg: cfg, tm: tm, reg: reg, metrics: reg.NewBot()}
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
		Shop:     r.shop, Meter: r.meter, Pvp: (*pvp.Pvp)(nil), Gear: r.gear, Warehouse: r.wh,
	})
	if r.wh != nil {
		r.wh.Hooks().QueueChain = r.m.QueueChain
	}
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

// useGear gives the bot the gear policy of a bot that equips and buys, the Expertise
// grade D and the real gear package under the market, whose plan is to buy the grocer's
// shirt for a bot that wears none; the market's listings are the gear's price hook.
func (r *rig) useGear() {
	r.t.Helper()
	r.p.Gear = botclient.GearPolicy{Equip: true, Buy: true, MaxGrade: 5, KeepAdena: 1000}
	r.w.Skills[botclient.ExpertiseSkill] = botclient.KnownSkill{ID: botclient.ExpertiseSkill, Level: 1}
	r.gear = gear.New(gear.Deps{
		World: r.w, Persona: r.p, Cfg: r.cfg, Shop: r.shop, Meter: r.meter,
		Build: func() facts.Build {
			return facts.Build{Build: botclient.Build{Kit: botclient.ClassKit{Gear: botclient.GearClass{Armor: "LIGHT", Weapons: []string{"SWORD"}, Shield: r.shield}}, Role: r.p.Role}}
		},
	})
	r.rebuild()
	r.gear.Hooks().Listings = r.m.Listings
}

// publish puts a listing of the store of kind at (x, 0) on the market board.
func (r *rig) publish(x int32, workshop bool, l botclient.MarketListing) {
	r.t.Helper()
	if r.cfg.Market == nil {
		r.cfg.Market = botclient.NewStoreRegistry([]Point{{}}, nil, 5, 150)
	}
	claim, ok := r.cfg.Market.Claim(Point{X: x}, workshop)
	if !ok || !r.cfg.Market.Publish(claim, l, t0) {
		r.t.Fatal("the board refused a listing")
	}
}

// sellListing is owner's sell store listing of rows.
func sellListing(owner int32, rows ...botclient.MarketSellRow) botclient.MarketListing {
	var l botclient.MarketListing
	l.SetKind(botclient.StoreKindSell)
	l.SetOwner(owner)
	l.SetName("seller")
	l.SetSell(rows)
	return l
}

// sellRow is a sell store row of count units of item at price each.
func sellRow(item, count, price int32) botclient.MarketSellRow {
	var r botclient.MarketSellRow
	r.SetItem(item)
	r.SetCount(count)
	r.SetPrice(price)
	return r
}

// buyListing is owner's buy store listing of the row of item wanted at price.
func buyListing(owner, item, count, price, wanted int32) botclient.MarketListing {
	var row botclient.MarketBuyRow
	row.SetItem(item)
	row.SetCount(count)
	row.SetPrice(price)
	row.SetWanted(wanted)
	var l botclient.MarketListing
	l.SetKind(botclient.StoreKindBuy)
	l.SetOwner(owner)
	l.SetName("buyer")
	l.SetBuy([]botclient.MarketBuyRow{row})
	return l
}

// useWarehouse gives the market a real warehouse, whose unlinked answer is the market's.
func (r *rig) useWarehouse() {
	r.t.Helper()
	wk := walk.New(r.w, &fakeClock{now: t0}, nil, r.metrics, nil, walk.Hooks{})
	r.wh = warehouse.New(warehouse.Deps{
		World: r.w, Persona: r.p, Cfg: r.cfg,
		Visitor:  errand.NewVisitor(errand.Config{World: r.w, Walker: wk, Cfg: r.cfg, AppearedAt: func() time.Time { return t0 }}),
		Recorder: errand.NewRecorder(r.w, nil, nil),
	})
	r.p.Warehouse.Reach = 8000
	r.rebuild()
}

// drive runs the warehouse request under way through the keeper in sight: its select, its
// page and its list of items, until it ends or sends a request, which it returns.
func (r *rig) drive(now time.Time, items ...botclient.WarehouseItem) (botclient.Action, bool) {
	r.t.Helper()
	for range 20 {
		if !r.wh.Running() {
			return botclient.Action{}, false
		}
		now = now.Add(2 * time.Second)
		a, ok := r.wh.Step(now)
		if !ok {
			return botclient.Action{}, false
		}
		if a.Kind() == botclient.ActHold || a.Kind() == 0 {
			continue
		}
		if a.Kind() == botclient.ActWarehouseWithdraw {
			return a, true
		}
		r.wh.Sent(a, now)
		switch a.Kind() {
		case botclient.ActSelect:
			r.w.Apply(botclient.MyTargetSelected{ObjectID: keeperObj}, now)
		case botclient.ActTalk:
			ev := botclient.NpcHtmlMessage{ObjectID: keeperObj, HTML: `<html><body><a action="bypass -h npc_` + itoa(keeperObj) + `_WithdrawP0">w</a></body></html>`}
			r.w.Apply(ev, now)
			r.wh.Event(ev, now)
		default:
			ev := botclient.WarehouseWithdrawList{Type: 1, Items: items}
			r.w.Apply(ev, now)
			r.wh.Event(ev, now)
		}
	}
	r.t.Fatal("the warehouse request did not settle")
	return botclient.Action{}, false
}

// know makes the private warehouse known, holding items: a keeper in sight and a look.
func (r *rig) know(items ...botclient.WarehouseItem) {
	r.t.Helper()
	r.w.Apply(botclient.NPCInfo{ObjectID: keeperObj, NPCID: keeper, Pos: Point{X: 100}}, t0)
	if !r.wh.StartPrivate(warehouse.SourceLook, warehouse.Request{Look: true, Reach: 5000}, t0) {
		r.t.Fatal("the look did not start")
	}
	r.drive(t0, items...)
	if !r.wh.Private().Known {
		r.t.Fatal("the private warehouse is unknown after the look")
	}
}

func itoa(n int32) string { return strconv.Itoa(int(n)) }
