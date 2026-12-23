package shop

import (
	"bytes"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"
	"github.com/fatal10110/acis_golang/shared/model/zone"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// grocer is the object id of the merchant the tests put in sight.
const grocer = int32(0x20000001)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("shop: a visit sets no timer") }

// visiting is the rig's shop with a visitor over a walker with no navigation,
// and a recorder that writes to log.
func (r *rig) visiting() *bytes.Buffer { return r.visitingWith(nil) }

// visitingWith is visiting with the party's answers for the visitor.
func (r *rig) visitingWith(party errand.Party) *bytes.Buffer {
	r.t.Helper()
	var log bytes.Buffer
	wk := walk.New(r.w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{})
	r.rebuild()
	r.s.d.Visitor = errand.NewVisitor(errand.Config{
		World: r.w, Walker: wk, Cfg: &botclient.BrainConfig{Persona: *r.p, Travel: r.tm},
		AppearedAt: func() time.Time { return t0 }, Party: party,
	})
	r.s.d.Recorder = errand.NewRecorder(r.w, slog.New(slog.NewTextHandler(&log, nil)), nil)
	return &log
}

// inSight puts the merchant in sight beside the bot.
func (r *rig) inSight() {
	r.w.Apply(botclient.NPCInfo{ObjectID: grocer, NPCID: merchant, Pos: botclient.Point{X: 100}}, t0)
}

// page is the merchant's page as the server sent it: the links it holds.
func (r *rig) page(links ...string) {
	r.w.Dialog = botclient.Dialog{ObjectID: grocer, Links: links}
}

// sent tells the shop the frame went out, as the kernel does.
func (r *rig) sent(a botclient.Action, now time.Time) { r.s.Sent(a, now) }

// TestVisitStarts checks the pick: the merchant in sight, else the spawn within
// reach; none is a search that found no merchant, which waits retryGap and counts
// a round; a shunned merchant is left alone and the gate holds the next one off.
func TestVisitStarts(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(r *rig)
		start   bool
		npcID   int32
		retries bool
	}{
		{name: "the spawn within reach", start: true, npcID: merchant},
		{name: "the merchant in sight beyond reach", setup: func(r *rig) { r.p.Shop.Reach = 0; r.inSight() }, start: true, npcID: merchant},
		{name: "the spawn beyond reach", setup: func(r *rig) { r.p.Shop.Reach = 500 }, retries: true},
		{name: "a shunned merchant", setup: func(r *rig) { r.s.shun(merchant, t0.Add(time.Minute)) }, retries: true},
		{name: "nothing wanted", setup: func(r *rig) {
			r.bag(adena(100000), stack(soe, 5), stack(lesser, 500), stack(soulshot, 1000), stack(spiritshot, 1000))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.bag(adena(100000))
			r.visiting()
			if tt.setup != nil {
				tt.setup(r)
			}
			if got := r.s.start(t0); got != tt.start {
				t.Fatalf("start = %v, want %v", got, tt.start)
			}
			if got := r.s.vis.v.NPCID(); got != tt.npcID {
				t.Errorf("visit to %d, want %d", got, tt.npcID)
			}
			if tt.retries {
				if r.s.rounds != 1 || !r.s.nextAt.Equal(t0.Add(retryGap)) {
					t.Errorf("rounds %d next %v, want one round and %v", r.s.rounds, r.s.nextAt, t0.Add(retryGap))
				}
				if r.s.start(t0.Add(time.Minute)) {
					t.Error("a visit started before retryGap")
				}
			}
		})
	}
}

// TestVisitGoals checks the gear goal's merchant goes first among the first
// tier's, and that a hook that is off leaves the pick as it was.
func TestVisitGoals(t *testing.T) {
	r := newRig(t, nil)
	r.bag(adena(100000))
	r.visiting()
	// Off: every hook answers as a feature that is off.
	if g := r.s.shopGoal(); g != nil {
		t.Errorf("ShopGoal off = %v, want none", g)
	}
	if g := r.s.merchantGoal([]int32{soe}); !slices.Equal(g, []int32{soe}) {
		t.Errorf("MerchantGoal off = %v, want the goal as it is", g)
	}
	var noted [][]botwire.BuyRow
	h := r.s.Hooks()
	h.ShopGoal = func() []int32 { return []int32{soe} }
	h.MerchantGoal = func(g []int32) []int32 { return append(g, lesser) }
	h.NoteBuy = func(rows []botwire.BuyRow) { noted = append(noted, rows) }
	if !r.s.start(t0) || r.s.vis.v.NPCID() != merchant {
		t.Fatal("no visit with the goal hooks set")
	}
	if len(noted) != 0 {
		t.Errorf("NoteBuy called %d times at the pick", len(noted))
	}
}

// TestVisitRequests plays a visit through a merchant in sight, selection, talk,
// page, sell link, sale, buy link, window and purchase, as the kernel's send does:
// every action is the one the rule returned, told back through Sent, and each
// answer is an Event.
func TestVisitRequests(t *testing.T) {
	r := newRig(t, nil)
	r.bag(adena(100000), stack(lesser, 0), stack(shortSword, 3))
	log := r.visiting()
	r.inSight()
	var noted [][]botwire.BuyRow
	r.s.Hooks().NoteBuy = func(rows []botwire.BuyRow) { noted = append(noted, rows) }
	now := t0

	next := func(want botclient.ActionKind) botclient.Action {
		t.Helper()
		a, ok := r.s.Rule(now)
		if !ok || a.Kind() != want {
			t.Fatalf("Rule = %v %v, want a frame of kind %v", a.Kind(), ok, want)
		}
		r.sent(a, now)
		return a
	}
	next(botclient.ActSelect)
	r.w.Target = grocer
	next(botclient.ActTalk)
	if !r.s.Active() || r.s.vis.v.Obj() != grocer {
		t.Fatalf("no visit to the merchant in sight")
	}
	if _, ok := r.s.Rule(now); !ok {
		t.Fatal("no wait for the page")
	}
	r.page(errand.NPCBypass(grocer, "sell"), errand.NPCBypass(grocer, "Buy 1"))
	r.s.Event(botclient.NpcHtmlMessage{ObjectID: grocer})
	now = now.Add(time.Second)
	a := next(botclient.ActBypass)
	if got, want := a.Object(), grocer; got != want {
		t.Errorf("bypass to %d, want %d", got, want)
	}
	// The sell window: the junk sword, whole.
	r.s.Event(botclient.SellList{Items: []botwire.ShopItem{{ObjectID: stack(shortSword, 3).ObjectID, TemplateID: shortSword, Count: 3}}})
	now = now.Add(time.Second)
	sale := next(botclient.ActSellItem)
	if sale.Object() != grocer || r.s.vis.step != stepSelling {
		t.Errorf("sale to %d at step %d", sale.Object(), r.s.vis.step)
	}
	// The inventory update that takes the sword answers the sale.
	r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: stack(shortSword, 3)}}}, now)
	r.s.Event(botclient.InventoryUpdate{})
	if r.s.vis.step != stepIdle || r.s.vis.sell {
		t.Errorf("the sale is not answered: step %d sell %v", r.s.vis.step, r.s.vis.sell)
	}
	// The page again, the buy link, its window and the purchase.
	r.page(errand.NPCBypass(grocer, "Buy 1"))
	r.s.vis.v.Reopen(true)
	now = now.Add(time.Second)
	next(botclient.ActBypass)
	r.s.Event(window(100000, sells(lesser, 20), sells(soe, soePrice)))
	now = now.Add(time.Second)
	buy := next(botclient.ActBuyItem)
	if buy.Object() != grocer || len(noted) != 1 {
		t.Errorf("purchase to %d, NoteBuy %d times", buy.Object(), len(noted))
	}
	r.s.Event(botclient.ItemList{})
	if r.s.vis.step != stepIdle {
		t.Errorf("the purchase is not answered: step %d", r.s.vis.step)
	}
	// Nothing left to ask: the visit ends, the next one retryGap away.
	if _, ok := r.s.Rule(now); ok {
		t.Error("a frame after the last list")
	}
	if r.s.Active() || r.s.rounds != 1 {
		t.Errorf("active %v rounds %d, want the visit ended in one round", r.s.Active(), r.s.rounds)
	}
	if log.Len() != 0 {
		t.Errorf("a clean visit gave up: %s", log.String())
	}
}

// TestVisitUnanswered checks a link the server left unanswered is given up once
// the wait ends, and that part of the visit is not tried again.
func TestVisitUnanswered(t *testing.T) {
	r := newRig(t, nil)
	r.bag(adena(100000))
	log := r.visiting()
	r.inSight()
	now := t0
	r.s.start(now)
	// The visit is at its merchant, its page open, and asks for a buylist.
	if a, ok := r.s.Rule(now); !ok || a.Kind() != botclient.ActSelect {
		t.Fatalf("first frame %v %v, want a select", a.Kind(), ok)
	}
	r.s.vis.v.Await(now.Add(replyTimeout))
	r.s.vis.step = stepAskBuy
	if a, ok := r.s.Rule(now.Add(time.Second)); !ok || a.Kind() != 0 {
		t.Errorf("a frame %v while the answer is awaited", a.Kind())
	}
	r.s.Rule(now.Add(replyTimeout + time.Second))
	for _, want := range []string{"errand=shop", "step=link", "reason=unanswered"} {
		if !bytes.Contains(log.Bytes(), []byte(want)) {
			t.Errorf("give-up line %q lacks %s", log.String(), want)
		}
	}
	if len(r.s.vis.lists) != 0 {
		t.Errorf("lists %v, want the unanswered one dropped", r.s.vis.lists)
	}
}

// TestTeleported checks a loading-screen teleport drops the visit with no shun,
// the next one due now and the rounds kept, and that Drop of the errand does the
// same; a shop with no visit under way keeps its gate.
func TestTeleported(t *testing.T) {
	r := newRig(t, nil)
	r.bag(adena(100000))
	r.visiting()
	r.s.Teleported(t0)
	if !r.s.nextAt.IsZero() {
		t.Errorf("no visit: nextAt %v moved", r.s.nextAt)
	}
	for _, drop := range []string{"Teleported", "Drop"} {
		r.s.rounds, r.s.armed = 3, true
		r.s.nextAt = time.Time{}
		if !r.s.start(t0) {
			t.Fatal("no visit to drop")
		}
		now := t0.Add(time.Minute)
		if drop == "Teleported" {
			r.s.Teleported(now)
		} else {
			e := r.s.Errand(func() time.Time { return now })
			if !e.Active() || !e.Town() || e.Name() != ErrandName || len(e.Visits()) != 1 || e.Visits()[0].NPCID() != merchant {
				t.Fatalf("errand %q active %v town %v visits %v", e.Name(), e.Active(), e.Town(), e.Visits())
			}
			e.Drop()
		}
		if r.s.Active() || !r.s.nextAt.Equal(now) || r.s.rounds != 3 || r.s.armed {
			t.Errorf("%s: active %v next %v rounds %d armed %v, want dropped, due now, 3 rounds", drop, r.s.Active(), r.s.nextAt, r.s.rounds, r.s.armed)
		}
		if r.s.shunned.Held(merchant, now) {
			t.Errorf("%s shunned the merchant", drop)
		}
	}
	if e := r.s.Errand(nil); e.Active() || e.Visits() != nil {
		t.Error("an idle shop is an errand under way")
	}
}

// TestEndShun checks a visit that gave up shuns its merchant for errand.ShunFor
// and waits retryGap, and an armed one ends with the next due at once.
func TestEndShun(t *testing.T) {
	r := newRig(t, nil)
	r.bag(adena(100000))
	r.visiting()
	r.s.start(t0)
	r.s.end(t0, true)
	if !r.s.shunned.Held(merchant, t0.Add(errand.ShunFor-time.Second)) || r.s.shunned.Held(merchant, t0.Add(errand.ShunFor)) {
		t.Errorf("the shun is %v, want errand.ShunFor", r.s.shunned)
	}
	if !r.s.nextAt.Equal(t0.Add(retryGap)) {
		t.Errorf("nextAt %v, want retryGap on", r.s.nextAt)
	}
	r.s.shunned = nil
	r.s.start(t0.Add(retryGap))
	r.s.armed = true
	r.s.end(t0, false)
	if !r.s.nextAt.Equal(t0) || r.s.armed {
		t.Errorf("armed end: nextAt %v armed %v, want due now, disarmed", r.s.nextAt, r.s.armed)
	}
}

// TestArmedBow checks the exports the supply trip and the gear errand call: a bow
// worn without its arrows makes the next visit due now, or arms the visit under
// way; the town preparation resets the gate.
func TestArmedBow(t *testing.T) {
	r := newRig(t, nil)
	r.bag(adena(100000))
	r.visiting()
	r.s.nextAt = t0.Add(time.Hour)
	r.s.ArmedBow(Item{TemplateID: shortSword})
	if !r.s.nextAt.Equal(t0.Add(time.Hour)) {
		t.Error("a sword armed the visit")
	}
	r.s.ArmedBow(Item{TemplateID: bow})
	if !r.s.nextAt.IsZero() {
		t.Errorf("nextAt %v, want due now", r.s.nextAt)
	}
	r.s.start(t0)
	r.s.ArmedBow(Item{TemplateID: bow})
	if !r.s.armed {
		t.Error("a visit under way is not armed")
	}
	r.s.nextAt = t0.Add(time.Hour)
	r.s.DueNow()
	if !r.s.nextAt.IsZero() || r.s.Rounds() != r.s.rounds {
		t.Errorf("DueNow left nextAt %v", r.s.nextAt)
	}
}

// TestEventBooks checks the item list and the inventory update tell the caller a
// wanted spellbook arrived, once.
func TestEventBooks(t *testing.T) {
	r := newRig(t, nil)
	r.visiting()
	r.s.WantBook(scroll)
	if r.s.Event(botclient.ItemList{}) {
		t.Error("a book arrived with none carried")
	}
	r.bag(stack(scroll, 1))
	if !r.s.Event(botclient.InventoryUpdate{}) {
		t.Error("the book carried did not arrive")
	}
	if r.s.Event(botclient.ItemList{}) || !r.s.Keeps(scroll) {
		t.Error("the held book arrived twice or is not kept")
	}
	if r.s.Event(botclient.TeleportToLocation{}) || r.s.Event(nil) {
		t.Error("another event moved the shop")
	}
}

// TestTownOf checks the town a spawn is reached from: the town zone that holds a
// point, then the circle around the nearest town, and none outside both.
func TestTownOf(t *testing.T) {
	dp := datapackOf()
	dp.Spawnlist.Makers[0].Spawns = append(dp.Spawnlist.Makers[0].Spawns,
		datapack.Spawn{NPCID: gatekeeper, Positions: []datapack.Position{{X: 0, Y: 0}}},
		datapack.Spawn{NPCID: gatekeeper, Positions: []datapack.Position{{X: 100000, Y: 0}}})
	dp.NPCs[gatekeeper] = datapack.NPC{Type: "Gatekeeper"}
	dp.Teleports = gatekeeperTeleports(gatekeeper)
	r := newRig(t, nil)
	r.tm = botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	r.rebuild()
	towns := r.tm.Towns()
	if len(towns) != 2 {
		t.Fatalf("towns %v, want two", towns)
	}
	tests := []struct {
		name string
		at   botclient.Point
		want botclient.Point
		ok   bool
	}{
		{name: "in the circle", at: botclient.Point{X: 3000}, want: towns[0], ok: true},
		{name: "in the other circle", at: botclient.Point{X: 99000, Y: 1000}, want: towns[1], ok: true},
		{name: "between", at: botclient.Point{X: 50000}},
	}
	for _, tt := range tests {
		got, ok := r.s.townOf(tt.at)
		if ok != tt.ok || got != tt.want {
			t.Errorf("%s: townOf = %v %v, want %v %v", tt.name, got, ok, tt.want, tt.ok)
		}
	}
	// A zone holds a point past the circle, and names the town it holds a gatekeeper of.
	r.tm = botclient.NewTravelMap(withTownZone(dp, -1000, 40000), botclient.DefaultSupplyConfig())
	r.rebuild()
	if got, ok := r.s.townOf(botclient.Point{X: 30000}); !ok || got != towns[0] {
		t.Errorf("townOf in a zone = %v %v, want %v", got, ok, towns[0])
	}
	if _, ok := r.s.townOf(botclient.Point{X: 50000}); ok {
		t.Error("townOf past the zone and the circle is a town")
	}
}

// TestRuleOff checks the shop with no visitor or in combat starts nothing.
func TestRuleOff(t *testing.T) {
	r := newRig(t, nil)
	r.bag(adena(100000))
	if _, ok := r.s.Rule(t0); ok || r.s.Active() {
		t.Error("a shop with no visitor started a visit")
	}
	r.visiting()
	r.w.Self.InCombat = true
	if _, ok := r.s.Rule(t0); ok || r.s.Active() {
		t.Error("a visit started in combat")
	}
}

// gatekeeper is a gatekeeper template of the town tests.
const gatekeeper = int32(30006)

// gatekeeperTeleports gives gatekeeper template id one standard destination.
func gatekeeperTeleports(id int32) travel.TeleportTable {
	return travel.TeleportTable{int(id): {{Kind: travel.KindStandard, PriceID: 57, PriceCount: 100, Location: location.Location{X: 500}}}}
}

// withTownZone is dp with a town zone over x0..x1.
func withTownZone(dp *datapack.Datapack, x0, x1 int) *datapack.Datapack {
	f, err := zone.NewCuboid(x0, x1, -1000, 1000, -1000, 1000)
	if err != nil {
		panic(err)
	}
	z, err := datapack.NewZone(f)
	if err != nil {
		panic(err)
	}
	z.TownID = 7
	out := *dp
	out.Zones.Towns = []datapack.Zone{z}
	return &out
}
