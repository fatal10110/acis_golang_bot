package botclient

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// newChainKeeperBrain is newChainBrain with crafterObj's workshop listing
// every step, a warehouse keeper in sight with a private Reach, the chain
// planned over the private warehouse holding stored and back in town from a
// supply trip (townArrival).
func newChainKeeperBrain(t *testing.T, stored []WarehouseItem, items ...Item) *Brain {
	t.Helper()
	b := newChainBrain(t, allChainFee, items...)
	m := b.cfg.Travel
	if m.spawns == nil {
		m.spawns = make(map[int32][]Point)
	}
	m.spawns[keeperNPC], m.keepers = []Point{{X: 300}}, map[int32]bool{keeperNPC: true}
	b.world.Apply(NPCInfo{ObjectID: keeperObj, NPCID: keeperNPC, Pos: Point{X: 300}}, t0)
	b.persona.Warehouse.Reach = privReach
	b.wh.private.Known, b.wh.private.Contents = true, stored
	b.planChain(t0)
	if b.chain.recipe != chainTop {
		t.Fatalf("chain recipe = %d, want %d", b.chain.recipe, chainTop)
	}
	b.townArrival()
	return b
}

// TestChainWithdraw checks the customer chain's withdrawal on a town visit
// (#818): the stored materials of the steps the stock covers, bottom-up, a
// surplus left stored, the steps cut where a lack, the fees or the
// half-speed band stop them (the band setting more), and none while the
// warehouse is unknown, back at a spot, with no keeper, not due, or when
// the carried stock already covers every step.
func TestChainWithdraw(t *testing.T) {
	now := at(time.Hour)
	whX := WarehouseItem{ObjectID: 900, TemplateID: chainX, Count: 2}
	whY := WarehouseItem{ObjectID: 901, TemplateID: chainY, Count: 1}
	whZ := WarehouseItem{ObjectID: 902, TemplateID: chainZ, Count: 1}
	rowX := WarehouseRow{TemplateID: chainX, Count: 2, Object: 900}
	rowY := WarehouseRow{TemplateID: chainY, Count: 1, Object: 901}
	rowZ := WarehouseRow{TemplateID: chainZ, Count: 1, Object: 902}
	all := []WarehouseItem{whX, whY, whZ}
	tests := []struct {
		name   string
		stored []WarehouseItem
		items  []Item
		edit   func(b *Brain)
		want   []WarehouseRow
		more   bool
	}{
		{name: "every step stored", stored: all, want: []WarehouseRow{rowX, rowY, rowZ}},
		{name: "surplus stays stored", stored: []WarehouseItem{{ObjectID: 900, TemplateID: chainX, Count: 10}, whY, whZ}, want: []WarehouseRow{rowX, rowY, rowZ}},
		{name: "carried stock used first", stored: all, items: []Item{carriedX}, want: []WarehouseRow{rowY, rowZ}},
		{name: "top step lacks its chainZ", stored: []WarehouseItem{whX, whY}, want: []WarehouseRow{rowX, rowY}},
		{name: "fee past the reserve pays the first step only", stored: all, edit: func(b *Brain) {
			b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemModified, Item: adenaStack(int32(b.reserve()) + 150)}}}, t0)
		}, want: []WarehouseRow{rowX}},
		{name: "half-speed band stops the top step", stored: all, edit: func(b *Brain) {
			b.cfg.Travel.weights = map[int32]int32{chainX: 100, chainY: 300, chainZ: 200}
			b.world.Self.Load, b.world.Self.MaxLoad = 0, 1000
		}, want: []WarehouseRow{rowX, rowY}, more: true},
		{name: "first step too heavy", stored: all, edit: func(b *Brain) {
			b.cfg.Travel.weights = map[int32]int32{chainX: 400}
			b.world.Self.Load, b.world.Self.MaxLoad = 0, 1000
		}, more: true},
		{name: "carried covers every step", stored: all, items: []Item{carriedX, carriedY, carriedZ}},
		{name: "unknown warehouse", stored: all, edit: func(b *Brain) { b.wh.private.Known = false }},
		{name: "back at a spot", stored: all, edit: func(b *Brain) { b.spot.held, b.spot.arrived = true, true }},
		{name: "no keeper", stored: all, edit: func(b *Brain) { b.cfg.Travel.keepers = nil }},
		{name: "not due", stored: all, edit: func(b *Brain) { b.chain.due = false }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newChainKeeperBrain(t, tt.stored, tt.items...)
			if tt.edit != nil {
				tt.edit(b)
			}
			b.queueChain(now)
			var got []WarehouseRow
			if b.wh.running {
				if b.wh.from != sourceChain || !b.wh.req.Private || len(b.wh.req.Deposit) != 0 || b.wh.req.Look {
					t.Fatalf("request %+v from source %d, want the chain's private withdrawal", b.wh.req, b.wh.from)
				}
				got = b.wh.req.Withdraw
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("withdraw %+v, want %+v", got, tt.want)
			}
			if b.chain.more != tt.more {
				t.Fatalf("more = %v, want %v", b.chain.more, tt.more)
			}
			if b.chain.due {
				t.Fatal("due still armed after the visit's request")
			}
		})
	}
}

// TestChainWithdrawThenOrder checks the acceptance flow of #818: the first
// step's chainX stored in the private warehouse, no step is orderable; the
// town visit withdraws it, and once it is carried the workshop in sight
// orders that step.
func TestChainWithdrawThenOrder(t *testing.T) {
	now := at(time.Hour)
	b := newChainKeeperBrain(t, []WarehouseItem{{ObjectID: 900, TemplateID: chainX, Count: 2}})
	w, ok := b.workshopOf(crafterObj, now)
	if !ok {
		t.Fatal("crafterObj's workshop unknown")
	}
	if _, ok := b.orderStep(w); ok {
		t.Fatal("orderStep before the withdrawal: want none, the material is stored")
	}
	b.queueChain(now)
	want := []WarehouseRow{{TemplateID: chainX, Count: 2, Object: 900}}
	if !b.wh.running || !reflect.DeepEqual(b.wh.req.Withdraw, want) {
		t.Fatalf("request %+v, want the stored chainX withdrawn", b.wh.req)
	}
	// The withdrawal lands: the errand over, chainX carried.
	b.wh.running = false
	b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: carriedX}}}, now)
	b.world.Apply(workshopChar(), now)
	r, ok := b.orderStep(w)
	if !ok || r.ID != chainLow {
		t.Fatalf("orderStep = %d %v, want chainLow", r.ID, ok)
	}
	b.chain.nextCheck = time.Time{}
	if !b.startOrder(now) || b.market.v.obj != crafterObj {
		t.Fatalf("startOrder: visit %+v, want the workshop visit", b.market.v)
	}
}

// TestChainWithdrawMore checks that a withdrawal by steps the band cut
// makes the next withdrawal due once the workshop visit ends (endOrders),
// and that a chain with nothing left does not.
func TestChainWithdrawMore(t *testing.T) {
	for _, more := range []bool{true, false} {
		b := newChainBrain(t, allChainFee)
		b.planChain(t0)
		b.chain.more = more
		b.endOrders(at(time.Minute))
		if b.chain.due != more || b.chain.more {
			t.Fatalf("more %v: due %v more %v after endOrders, want due %v", more, b.chain.due, b.chain.more, more)
		}
	}
}

// TestStashTakesChainMaterials checks the stash's decision of #818: a
// material the customer chain keeps (chainKeeps) is stashed as any kept
// weighted item, the chain being planned over the private warehouse and
// its withdrawal (queueChain) bringing back each step's share within the
// half-speed band.
func TestStashTakesChainMaterials(t *testing.T) {
	for _, chain := range []bool{true, false} {
		b := newChainBrain(t, allChainFee, carriedY)
		b.cfg.Travel.weights = map[int32]int32{chainY: 50}
		b.planChain(t0)
		if !chain {
			b.chain.recipe = 0
		} else if !b.chainKeeps(chainY) {
			t.Fatal("chain does not keep chainY")
		}
		w := b.worn()
		if !b.stashes(carriedY, &w) {
			t.Fatalf("chain %v: stashes(chainY) = false, want true", chain)
		}
	}
}

// TestChainWithdrawBeforeOrder checks that a town visit withdraws the
// chain's stored steps before the workshop visit even while the bot carries
// the first step's materials (#818): rule "warehouse" goes first with the
// stored chainY and chainZ, and once they are carried the workshop visit
// starts and orders from the first step up.
func TestChainWithdrawBeforeOrder(t *testing.T) {
	stored := []WarehouseItem{{ObjectID: 901, TemplateID: chainY, Count: 1}, {ObjectID: 902, TemplateID: chainZ, Count: 1}}
	b := newChainKeeperBrain(t, stored, carriedX)
	b.world.Apply(workshopChar(), t0)
	runTrainerSteps(t, b, []trainerStep{
		{name: "the withdrawal first", wantRule: "warehouse", wantKind: actSelect},
	})
	want := []WarehouseRow{{TemplateID: chainY, Count: 1, Object: 901}, {TemplateID: chainZ, Count: 1, Object: 902}}
	if !b.wh.running || b.wh.from != sourceChain || !reflect.DeepEqual(b.wh.req.Withdraw, want) {
		t.Fatalf("request %+v from %d, want the chain's withdrawal %+v", b.wh.req, b.wh.from, want)
	}
	if b.market.active() {
		t.Fatalf("market visit %+v started ahead of the withdrawal", b.market.v)
	}
	// The withdrawal lands: the errand over, chainY and chainZ carried.
	now := at(time.Minute)
	b.wh.running = false
	b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: carriedY}, {State: ItemAdded, Item: carriedZ}}}, now)
	b.world.Apply(workshopChar(), now)
	if b.chainPending(now) {
		t.Fatal("chain withdrawal still pending after it landed")
	}
	b.chain.nextCheck = time.Time{}
	if rule, _ := b.decide(now); rule != "market" || b.market.v.obj != crafterObj {
		t.Fatalf("decide = rule %q visit %+v, want the workshop visit", rule, b.market.v)
	}
	w, _ := b.workshopOf(crafterObj, now)
	if r, ok := b.orderStep(w); !ok || r.ID != chainLow {
		t.Fatalf("orderStep = %d %v, want chainLow", r.ID, ok)
	}
	for _, id := range []int32{chainMid, chainTop} {
		for _, m := range b.cfg.Travel.recipes[id].Materials {
			if m.ItemID != chainA && m.ItemID != chainB && !b.carriesAll([]datapack.Ingredient{m}) {
				t.Fatalf("step %d: material %d not carried", id, m.ItemID)
			}
		}
	}
}

// TestChainPendingYieldsNothing checks that a due withdrawal with nothing to
// withdraw (the stored step short of a lack) holds the workshop visit only
// until its open: queueChain consumes it and orders go on.
func TestChainPendingYieldsNothing(t *testing.T) {
	now := at(time.Hour)
	b := newChainKeeperBrain(t, []WarehouseItem{{ObjectID: 902, TemplateID: chainZ, Count: 1}}, carriedX)
	if !b.chainPending(now) {
		t.Fatal("chain withdrawal not pending on arrival with chainZ stored")
	}
	b.queueChain(now)
	if b.wh.running || b.chainPending(now) {
		t.Fatalf("running %v pending %v, want nothing withdrawn and nothing pending", b.wh.running, b.chainPending(now))
	}
	b.world.Apply(workshopChar(), now)
	b.chain.nextCheck = time.Time{}
	if !b.startOrder(now) || b.market.v.obj != crafterObj {
		t.Fatalf("startOrder: visit %+v, want the workshop visit", b.market.v)
	}
}

// TestChainNextKeeper checks that the chain's withdrawal, ended at a keeper
// whose pages link no private warehouse (Rant, a freightman), goes at once
// to the next keeper with the same rows. Rant (450) is nearer the bot
// (520) than the keeper (300).
func TestChainNextKeeper(t *testing.T) {
	stored := []WarehouseItem{{ObjectID: 900, TemplateID: chainX, Count: 2}, {ObjectID: 901, TemplateID: chainY, Count: 1}}
	b := newChainKeeperBrain(t, stored)
	m := b.cfg.Travel
	m.spawns[rantNPC], m.keepers[rantNPC] = []Point{{X: 450}}, true
	b.world.Apply(NPCInfo{ObjectID: rantObj, NPCID: rantNPC, Pos: Point{X: 450}}, t0)
	runTrainerSteps(t, b, []trainerStep{
		{name: "select Rant", wantRule: "warehouse", wantKind: actSelect},
		{name: "talk", at: time.Second, events: []Event{MyTargetSelected{ObjectID: rantObj}}, wantRule: "warehouse", wantKind: actTalk},
		{name: "chat link", at: 2 * time.Second, events: []Event{keeperPage(rantObj, "Chat 1")}, wantRule: "warehouse", wantKind: actBypass, wantPayload: chatBypass(rantObj, "1")},
		{name: "freight page: talk again", at: 3 * time.Second, events: []Event{keeperPage(rantObj, "DepositF", "WithdrawF", "Chat 0")}, wantRule: "warehouse", wantKind: actTalk},
		{name: "first page again: the next keeper", at: 4 * time.Second, events: []Event{keeperPage(rantObj, "Chat 1")}, wantRule: "warehouse", wantKind: actSelect},
	})
	want := []WarehouseRow{{TemplateID: chainX, Count: 2, Object: 900}, {TemplateID: chainY, Count: 1, Object: 901}}
	if !b.wh.noPrivate[rantNPC] || b.wh.v.npcID != keeperNPC || b.wh.from != sourceChain || !reflect.DeepEqual(b.wh.req.Withdraw, want) {
		t.Fatalf("marks %v, request %+v from %d at keeper %d; want Rant marked and the withdrawal %+v at keeper %d", b.wh.noPrivate, b.wh.req, b.wh.from, b.wh.v.npcID, want, keeperNPC)
	}
}
