package project

import (
	"bytes"
	"log/slog"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/clan"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/market"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

// The tests' cast: the bot, a grocer and a warehouse keeper, a chest piece, the materials, and the
// recipes with their scrolls.
//
// rShirt makes the shirt (a gear project: the bot wears none) from two matA. rProd makes prod from a
// mid and two gem (a margin project: prod is worth 500000), and rMid the mid from a matA and a matB:
// the chain of rProd lacks matA (the grocer sells it), matB and gem (no merchant sells them, so the
// spot choice hunts them).
const (
	selfID    = int32(0x10000001)
	grocer    = int32(30004)
	keeperNPC = int32(30100)

	shirt int32 = 3
	// chest2 fills the shirt's slot, sword another.
	chest2 int32 = 4
	sword  int32 = 1
	matA   int32 = 7001
	matB   int32 = 7002
	mid    int32 = 7003
	gem    int32 = 7010
	prod   int32 = 7020

	rShirt, rProd, rMid    int32 = 11, 12, 13
	scShirt, scProd, scMid int32 = 1101, 1102, 1103
	// scShot is the scroll of rShot, which makes a player's shot: a sale scroll that goes first.
	scShot, rShot int32 = 1104, 14
	shotTmpl      int32 = 1835
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer {
	panic("project: a decision sets no timer")
}

// at is the test clock t0 plus d.
func at(d time.Duration) time.Time { return t0.Add(d) }

// datapackOf is the cast above: the grocer sells matA; the keeper's warehouse stands at (100, 0).
func datapackOf() *datapack.Datapack {
	return &datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{
			Spawns: []datapack.Spawn{{NPCID: grocer, Positions: []datapack.Position{{X: 5000}}}, {NPCID: keeperNPC, Positions: []datapack.Position{{X: 100}}}},
		}}},
		NPCs:     map[int32]datapack.NPC{grocer: {Type: "Merchant"}, keeperNPC: {Type: "WarehouseKeeper"}},
		BuyLists: []datapack.BuyList{{ID: 14, NPCID: grocer, Products: []datapack.Product{{ItemID: matA, Price: 100}}}},
		Items: map[int32]datapack.Item{
			shirt:    {ID: shirt, Type: "Armor", BodyPart: "chest", Kind: "LIGHT", Price: 2430, Weight: 1},
			chest2:   {ID: chest2, Type: "Armor", BodyPart: "chest", Kind: "LIGHT", Price: 3000, Weight: 1},
			sword:    {ID: sword, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 1000, Weight: 1},
			matA:     {ID: matA, Price: 100, Weight: 1},
			matB:     {ID: matB, Price: 50, Weight: 1},
			mid:      {ID: mid, Price: 400, Weight: 1},
			gem:      {ID: gem, Price: 300, Weight: 1},
			prod:     {ID: prod, Price: 500000, Weight: 1},
			scShirt:  {ID: scShirt, Price: 9000, Weight: 1},
			scProd:   {ID: scProd, Price: 90000, Weight: 1},
			scMid:    {ID: scMid, Price: 40000, Weight: 1},
			scShot:   {ID: scShot, Price: 60000, Weight: 1},
			shotTmpl: {ID: shotTmpl, Price: 30, Weight: 1},
		},
		Prices: map[int32]int32{
			shirt: 2430, matA: 100, matB: 50, mid: 400, gem: 300, prod: 500000,
			scShirt: 9000, scProd: 90000, scMid: 40000, scShot: 60000, shotTmpl: 30,
		},
		Grades: map[int32]int{shirt: 1, mid: 1, prod: 1, shotTmpl: 1},
		Recipes: map[int32]datapack.Recipe{
			rShirt: {ID: rShirt, ScrollID: scShirt, Level: 1, MPCost: 10, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: matA, Count: 2}}, Product: datapack.Ingredient{ItemID: shirt, Count: 1}},
			rProd:  {ID: rProd, ScrollID: scProd, Level: 2, MPCost: 20, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: mid, Count: 1}, {ItemID: gem, Count: 2}}, Product: datapack.Ingredient{ItemID: prod, Count: 1}},
			rMid:   {ID: rMid, ScrollID: scMid, Level: 1, MPCost: 10, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: matA, Count: 1}, {ItemID: matB, Count: 1}}, Product: datapack.Ingredient{ItemID: mid, Count: 1}},
			rShot:  {ID: rShot, ScrollID: scShot, Level: 1, MPCost: 10, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: matA, Count: 1}}, Product: datapack.Ingredient{ItemID: shotTmpl, Count: 100}},
		},
		Stackable: map[int32]bool{matA: true, matB: true, gem: true, mid: true},
	}
}

// rig is a Project on a level 15 bot at the world's origin, no navigation: every straight line is
// open. The shop, the use meter, the warehouse, the gear, the market and the trade under it are the
// real ones; the clan, the trip, the supply trip, the spots, the valuables, the party and the shots are
// off (nil) unless a test builds them.
type rig struct {
	t    *testing.T
	w    *botclient.World
	p    *botclient.Persona
	cfg  *botclient.BrainConfig
	tm   *botclient.TravelMap
	book *botclient.ProjectBook
	shop *shop.Shop
	wh   *warehouse.Warehouse
	gear *gear.Gear
	mk   *market.Market
	tr   *trade.Trade
	pj   *Project
	// wk, meter and visitor are the walker, the use meter and the visitor the real collaborators a test builds on top are given.
	wk      *walk.Walker
	meter   *usemeter.Meter
	visitor *errand.Visitor
	metrics *botmetrics.Bot
	// log2 and metrics2 are the logger and metrics of the collaborators built over the rig's own.
	log2     *slog.Logger
	metrics2 *botmetrics.Bot
	log      bytes.Buffer
	clock    *fakeClock
}

// newRig is a rig carrying items, its persona the default one with the project on, its book holding
// kept (nil for none).
func newRig(t *testing.T, kept *botclient.Project, mod func(*botclient.Persona), items ...botclient.Item) *rig {
	t.Helper()
	return newRigDP(t, datapackOf(), kept, mod, items...)
}

func newRigDP(t *testing.T, dp *datapack.Datapack, kept *botclient.Project, mod func(*botclient.Persona), items ...botclient.Item) *rig {
	t.Helper()
	p := botclient.DefaultPersona()
	p.IdleChance, p.AutoShots = 0, false
	p.Potions, p.Supply = nil, botclient.SupplyPolicy{Refill: 25}
	p.Shop.Restock = nil
	p.Shop.KeepAdena, p.Gear.KeepAdena = 1000, 1000
	p.Gear = botclient.GearPolicy{Equip: true, Buy: false, MaxGrade: 5, KeepAdena: 1000}
	p.Project = botclient.DefaultProjectPolicy()
	p.Warehouse.Reach = 8000
	if mod != nil {
		mod(&p)
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", Level: 15, RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP = 100, 100, 100, 100
	w.Skills[botclient.ExpertiseSkill] = botclient.KnownSkill{ID: botclient.ExpertiseSkill, Level: 1}
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	w.Apply(botclient.ItemList{Items: items}, t0)
	tm := botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	book := botclient.NewProjectBook(kept)
	cfg := &botclient.BrainConfig{Persona: p, Travel: tm}
	cfg.SetProjects(book)
	r := &rig{t: t, w: w, p: &cfg.Persona, cfg: cfg, tm: tm, book: book, clock: &fakeClock{now: t0}}
	reg := botmetrics.NewRegistry()
	metrics := reg.NewBot()
	meter := usemeter.New(usemeter.Deps{World: w, Persona: r.p, Travel: tm})
	r.shop = shop.New(shop.Deps{World: w, Persona: r.p, Travel: tm, Meter: meter})
	wk := walk.New(w, r.clock, nil, metrics, nil, walk.Hooks{})
	r.wk, r.meter = wk, meter
	visitor := errand.NewVisitor(errand.Config{World: w, Walker: wk, Cfg: cfg, AppearedAt: func() time.Time { return t0 }})
	r.visitor, r.metrics = visitor, metrics
	log := slog.New(slog.NewJSONHandler(&r.log, nil))
	r.wh = warehouse.New(warehouse.Deps{World: w, Persona: r.p, Cfg: cfg, Visitor: visitor, Recorder: errand.NewRecorder(w, nil, nil)})
	r.gear = gear.New(gear.Deps{
		World: w, Persona: r.p, Cfg: cfg, Shop: r.shop, Meter: meter,
		Build: func() facts.Build {
			return facts.Build{Build: botclient.Build{Kit: botclient.ClassKit{Gear: botclient.GearClass{Armor: "LIGHT", Weapons: []string{"SWORD"}}}, Role: r.p.Role}}
		},
	})
	r.log2, r.metrics2 = log, metrics
	r.mk = r.newMarket(nil)
	r.tr = trade.New(trade.Deps{
		World: w, Persona: r.p, Cfg: cfg, Walker: wk, Recorder: errand.NewRecorder(w, log, nil),
		Rand: rand.New(rand.NewPCG(1, 2)), Log: log, Shop: r.shop,
	})
	r.pj = New(Deps{
		World: w, Persona: r.p, Cfg: cfg, Book: book, Log: log,
		Warehouse: r.wh, Gear: r.gear, Market: r.mk, Trade: r.tr, Shop: r.shop,
	})
	r.wire()
	return r
}

// newMarket is the rig's market over trip tp (nil for none): the market answers the customer sale's town
// (SaleTown) through the trip's.
func (r *rig) newMarket(tp *trip.Trip) *market.Market {
	return market.New(market.Deps{
		World: r.w, Persona: r.p, Cfg: r.cfg, Visitor: r.visitor, Recorder: errand.NewRecorder(r.w, r.log2, r.metrics2), Metrics: r.metrics2,
		Shop: r.shop, Meter: r.meter, Gear: r.gear, Warehouse: r.wh, Trip: tp,
	})
}

// wire sets the hooks the entry sets, the ones the project's methods read of the packages below: the
// trade's and the market's reads of the project, and the warehouse's queue.
func (r *rig) wire() {
	h := r.tr.Hooks()
	h.ProjectsOn, h.ProjectRecipe, h.ProjectScroll = r.pj.On, r.pj.Recipe, r.pj.Scroll
	h.ProjectComplete, h.ProjectOrderable = r.pj.Complete, r.pj.Orderable
	h.ReadBoard, h.ChainStock, h.WorkshopCovers = r.mk.Board, r.mk.ChainStock, r.mk.WorkshopCovers
	mh := r.mk.Hooks()
	mh.ProjectOpen, mh.ProjectOn = r.pj.Open, r.pj.On
	r.wh.Hooks().QueueProject = r.pj.Queue
}

// adena is the adena stack.
func adena(n int32) botclient.Item { return botclient.Item{ObjectID: 1, TemplateID: 57, Count: n} }

// stack is n units of template tmpl carried as object obj.
func stack(obj, tmpl, n int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: tmpl, Count: n, SubCategory: 5}
}

// scrollOf is the scroll of template tmpl carried as obj.
func scrollOf(obj, tmpl int32) botclient.Item { return stack(obj, tmpl, 1) }

// carry replaces what the bot carries.
func (r *rig) carry(items ...botclient.Item) {
	r.w.Apply(botclient.ItemList{Items: items}, t0)
}

// tick is one decision of the project at now.
func (r *rig) tick(now time.Time) {
	r.pj.Tick(now)
	r.clock.now = now
}

// opened is the recipe of the open project, 0 for none.
func (r *rig) opened() int32 { return r.book.Open().Recipe }

// logged reports whether a record of msg was written whose text holds fragment.
func (r *rig) logged(msg, fragment string) bool {
	for _, line := range strings.Split(r.log.String(), "\n") {
		if strings.Contains(line, `"msg":"`+msg+`"`) && strings.Contains(line, fragment) {
			return true
		}
	}
	return false
}

// keeperObj is the keeper in sight.
const keeperObj = int32(0x20000001)

// drive runs the warehouse request under way through the keeper in sight: its select, its page and
// its list of items, until it ends or sends a withdrawal or a deposit, which it returns. A deposit's
// list holds what the bot carries; a withdrawal's, items.
func (r *rig) drive(now time.Time, items ...botclient.WarehouseItem) (botclient.Action, bool) {
	r.t.Helper()
	obj := strconv.Itoa(int(keeperObj))
	for range 20 {
		if !r.wh.Running() {
			return botclient.Action{}, false
		}
		now = now.Add(2 * time.Second)
		a, ok := r.wh.Step(now)
		if !ok {
			// A look ends its transaction and the request goes on.
			continue
		}
		if a.Kind() == botclient.ActHold || a.Kind() == 0 {
			continue
		}
		if a.Kind() == botclient.ActWarehouseWithdraw || a.Kind() == botclient.ActWarehouseDeposit {
			return a, true
		}
		r.wh.Sent(a, now)
		switch a.Kind() {
		case botclient.ActSelect:
			r.w.Apply(botclient.MyTargetSelected{ObjectID: keeperObj}, now)
		case botclient.ActTalk:
			ev := botclient.NpcHtmlMessage{ObjectID: keeperObj, HTML: `<html><body><a action="bypass -h npc_` + obj + `_DepositP">d</a><a action="bypass -h npc_` + obj + `_WithdrawP0">w</a></body></html>`}
			r.w.Apply(ev, now)
			r.wh.Event(ev, now)
		default:
			var ev botclient.Event = botclient.WarehouseWithdrawList{Type: 1, Items: items}
			if strings.Contains(strings.ReplaceAll(string(a.Payload()), "\x00", ""), "Deposit") {
				var held []botclient.WarehouseItem
				for _, it := range r.w.Inventory.Items {
					held = append(held, botclient.WarehouseItem{ObjectID: it.ObjectID, TemplateID: it.TemplateID, Count: it.Count})
				}
				ev = botclient.WarehouseDepositList{Type: 1, Adena: 100000, Items: held}
			}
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
	r.w.Apply(botclient.NPCInfo{ObjectID: keeperObj, NPCID: keeperNPC, Pos: Point{X: 100}}, t0)
	if !r.wh.StartPrivate(warehouse.SourceLook, warehouse.Request{Look: true, Reach: 5000}, t0) {
		r.t.Fatal("the look did not start")
	}
	r.drive(t0, items...)
	if !r.wh.Private().Known {
		r.t.Fatal("the private warehouse is unknown after the look")
	}
}

// stored is a warehouse row of n units of template tmpl as object obj.
func stored(obj, tmpl, n int32) botclient.WarehouseItem {
	return botclient.WarehouseItem{ObjectID: obj, TemplateID: tmpl, Count: n}
}

// The clan the member plays in.
const (
	memberClan = int32(88)
	crafterBot = int32(0x10000f01)
)

// useClan makes the bot a clan member whose clan has a crafter of the chain on the board, with the
// real clan under the project: its hooks are the project's, as the entry sets them.
func (r *rig) useClan() *clan.Clan {
	r.t.Helper()
	r.p.ClanMember = true
	r.w.Clan.ID = memberClan
	board := botclient.NewCraftBoard()
	board.Publish(memberClan, botclient.CrafterEntry{Bot: crafterBot, Name: "crafter", Recipes: []int32{rProd, rMid}})
	r.cfg.CraftBoard = board
	c := clan.New(clan.Deps{
		World: r.w, Persona: r.p, Cfg: r.cfg,
		Running: r.wh.Running, Clan: r.wh.Clan,
		Now: func() time.Time { return r.clock.now },
	})
	c.Wire()
	h := c.Hooks()
	h.ProjectRows, h.ProjectTo = r.pj.ClanRows, r.pj.ClanTo
	h.ProjectOpen = func() int32 { recipe, _ := r.pj.Open(); return recipe }
	r.pj.d.Clan = c
	return c
}

// memberVisit asks the member's clan visit for its request at now, as the warehouse errand does: a
// supply trip's arrival made it due.
func (r *rig) memberVisit(now time.Time) warehouse.Request {
	r.t.Helper()
	r.p.Supply.InTown(r.w)
	return r.p.Warehouse.Want(r.w, botclient.WarehouseStatus{}, now)
}

// workshop publishes a workshop listing of owner at x, its crafter's Create Item level createItem
// and max MP 500, listing recipes.
func (r *rig) workshop(owner, x, createItem int32, recipes ...int32) {
	r.t.Helper()
	if r.cfg.Market == nil {
		r.cfg.Market = botclient.NewStoreRegistry([]Point{{}, {X: 20000}}, nil, 5, 150)
	}
	claim, ok := r.cfg.Market.Claim(Point{X: x}, true)
	var l botclient.MarketListing
	l.SetKind(botclient.StoreKindManufacture)
	l.SetOwner(owner)
	l.SetName("crafter")
	l.SetCreateItem(createItem)
	l.SetMaxMP(500)
	var rows []botclient.MarketCraftRow
	for _, id := range recipes {
		var row botclient.MarketCraftRow
		row.SetRecipe(id)
		row.SetFee(10)
		rows = append(rows, row)
	}
	l.SetCraft(rows)
	if !ok || !r.cfg.Market.Publish(claim, l, t0) {
		r.t.Fatal("the board refused a workshop listing")
	}
}

// keeperInSight puts the warehouse keeper in sight 100 units east.
func (r *rig) keeperInSight() {
	r.w.Apply(botclient.NPCInfo{ObjectID: keeperObj, NPCID: keeperNPC, Pos: Point{X: 100}}, t0)
}
