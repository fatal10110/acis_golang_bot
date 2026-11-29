package botclient

import (
	"reflect"
	"testing"
	"time"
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

// TestStashLeavesChainMaterials checks the stash's decision of #818: a
// material the customer chain keeps (chainKeeps) stays carried, for the
// workshop; without a chain it is stashed as any kept weighted item.
func TestStashLeavesChainMaterials(t *testing.T) {
	for _, chain := range []bool{true, false} {
		b := newChainBrain(t, allChainFee, carriedY)
		b.cfg.Travel.weights = map[int32]int32{chainY: 50}
		b.planChain(t0)
		if !chain {
			b.chain.recipe = 0
		}
		w := b.worn()
		if got := b.stashes(carriedY, &w); got == chain {
			t.Fatalf("chain %v: stashes(chainY) = %v, want %v", chain, got, !chain)
		}
	}
}
