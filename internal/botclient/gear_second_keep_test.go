package botclient

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// newSecondSetBrain is newSpotSetBrain (monsters at the near spot hitting
// with P. Atk 10) buying gear, its merchant selling the pieces of the STR
// and evasion sets, each of a known weight, a warehouse keeper in sight and
// its own warehouse known empty, carrying items.
func newSecondSetBrain(t *testing.T, items ...Item) *Brain {
	t.Helper()
	b := newSpotSetBrain(t, 10, items...)
	b.persona.Gear.Buy = true
	m := b.cfg.Travel
	var products []datapack.Product
	for _, id := range []int32{strChest, strLegs, evaChest, evaLegs} {
		products = append(products, datapack.Product{ItemID: id, Price: 2000})
	}
	m.shops, m.cheapest = indexShops([]datapack.BuyList{{ID: 1, NPCID: gearMerchant, Products: products}})
	tmpl := make(map[int32]datapack.Item)
	for id, g := range m.gear {
		tmpl[id] = g.tmpl
	}
	m.gear, m.shopGear = indexGear(tmpl, m.cheapest)
	m.weights = map[int32]int32{strChest: 8000, strLegs: 4000, evaChest: 7000, evaLegs: 3500}
	m.spawns[keeperNPC] = []Point{{X: 300}}
	m.keepers = map[int32]bool{keeperNPC: true}
	b.world.Apply(NPCInfo{ObjectID: keeperObj, NPCID: keeperNPC, Pos: Point{X: 300}}, t0)
	b.persona.Warehouse.Reach = privReach
	b.wh.private = WarehouseStatus{Known: true}
	return walkOn(t, b)
}

// TestSecondSetRows checks the two sets of the build (rowSets): the
// evasion set against the reference monster and the STR set against a
// harmless target, whatever the bot wears and wherever it farmed.
func TestSecondSetRows(t *testing.T) {
	for _, tt := range []struct {
		name  string
		items []Item
		spot  int
	}{
		{"naked", nil, -1},
		{"wearing the evasion set", setItems(501, evaChest, evaLegs, true), -1},
		{"wearing the STR set at the harmless spot", setItems(501, strChest, strLegs, true), spotHarmless},
		{"wearing the evasion set at the deadly spot", setItems(501, evaChest, evaLegs, true), spotDeadly},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := newSecondSetBrain(t, tt.items...)
			if tt.spot >= 0 {
				farm(b, tt.spot)
			}
			w := b.worn()
			sets, n := b.rowSets(&w)
			if n != 2 || sets[0].pieces[slotBody] != evaChest || sets[1].pieces[slotBody] != strChest {
				t.Fatalf("rowSets = %d sets, chests %d and %d, want the evasion set then the STR set", n, sets[0].pieces[slotBody], sets[1].pieces[slotBody])
			}
		})
	}
}

// TestSecondSetBuy checks the affordability gate (#1040): wearing the
// evasion set, the bot buys the STR set once the adena past the gear
// tier's floor pays for both pieces, not before (it does not save for a
// second set), and not while its warehouse is unknown or holds the set; it
// buys the first set before any second.
func TestSecondSetBuy(t *testing.T) {
	second := []int32{strChest, strLegs}
	probe := newSecondSetBrain(t, setItems(501, evaChest, evaLegs, true)...)
	gate := probe.spend(second) + probe.floor(tierGear)
	first := []int32{evaChest, evaLegs}
	firstGate := probe.spend(first) + probe.floor(tierGear)
	strWorn := setItems(501, strChest, strLegs, true)
	tests := []struct {
		name  string
		items []Item
		adena int64
		edit  func(b *Brain)
		want  []int32
	}{
		{name: "below the gate", items: setItems(501, evaChest, evaLegs, true), adena: gate - 1},
		{name: "at the gate", items: setItems(501, evaChest, evaLegs, true), adena: gate, want: second},
		{name: "above the gate", items: setItems(501, evaChest, evaLegs, true), adena: gate + 5000, want: second},
		{name: "warehouse unknown", items: setItems(501, evaChest, evaLegs, true), adena: gate + 5000, edit: func(b *Brain) { b.wh.private = WarehouseStatus{} }},
		{name: "stored", items: setItems(501, evaChest, evaLegs, true), adena: gate + 5000, edit: func(b *Brain) {
			b.wh.private.Contents = []WarehouseItem{{ObjectID: 901, TemplateID: strChest, Count: 1}, {ObjectID: 902, TemplateID: strLegs, Count: 1}}
		}},
		{name: "first set not owned", adena: 2 * gate, want: first},
		// Holding only the second set whole, the first may be stored unseen
		// (unseen): no purchase until the warehouse is known.
		{name: "second set held, warehouse unknown", items: strWorn, adena: firstGate + 5000, edit: func(b *Brain) { b.wh.private = WarehouseStatus{} }},
		{name: "second set held, first stored", items: strWorn, adena: firstGate + 5000, edit: func(b *Brain) {
			b.wh.private.Contents = []WarehouseItem{{ObjectID: 901, TemplateID: evaChest, Count: 1}, {ObjectID: 902, TemplateID: evaLegs, Count: 1}}
		}},
		{name: "second set held, warehouse empty", items: strWorn, adena: firstGate + 5000, want: first},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newSecondSetBrain(t, append(tt.items, adenaStack(int32(tt.adena)))...)
			if tt.edit != nil {
				tt.edit(b)
			}
			ids, set := b.gearPlan()
			slices.Sort(ids)
			slices.Sort(set)
			if !slices.Equal(ids, tt.want) || !slices.Equal(set, tt.want) {
				t.Fatalf("gearPlan = %v, set %v, want %v", ids, set, tt.want)
			}
		})
	}
}

// TestSecondSetPlanCache checks that the kept gear plan follows the
// private warehouse (planCache keys Known and Contents): the plan made
// while it is unknown buys no second set, and once it is known empty the
// next plan does.
func TestSecondSetPlanCache(t *testing.T) {
	probe := newSecondSetBrain(t, setItems(501, evaChest, evaLegs, true)...)
	gate := probe.spend([]int32{strChest, strLegs}) + probe.floor(tierGear)
	b := newSecondSetBrain(t, append(setItems(501, evaChest, evaLegs, true), adenaStack(int32(gate+5000)))...)
	b.wh.private = WarehouseStatus{}
	if ids, set := b.gearPlan(); len(ids) != 0 || len(set) != 0 {
		t.Fatalf("gearPlan with the warehouse unknown = %v, set %v, want nothing", ids, set)
	}
	b.wh.private = WarehouseStatus{Known: true}
	ids, set := b.gearPlan()
	slices.Sort(ids)
	slices.Sort(set)
	if want := []int32{strChest, strLegs}; !slices.Equal(ids, want) || !slices.Equal(set, want) {
		t.Fatalf("gearPlan with the warehouse known empty = %v, set %v, want %v", ids, set, want)
	}
}

// TestSecondSetShedLast checks the overweight recovery against the spare
// set (#1040): from the immobile band the bot drops a stack it would sell
// before the heavier set it keeps, and the set only when nothing else is
// left to drop.
func TestSecondSetShedLast(t *testing.T) {
	plain := Item{ObjectID: 521, TemplateID: plainChest, Count: 1, BodySlot: bodyParts["chest"]}
	for _, tt := range []struct {
		name  string
		items []Item
		want  int32
	}{
		{"a stack to sell", append(setItems(511, strChest, strLegs, false), plain), 521},
		{"only the set", setItems(511, strChest, strLegs, false), 511},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := newSecondSetBrain(t, append(setItems(501, evaChest, evaLegs, true), tt.items...)...)
			b.cfg.Travel.weights[plainChest] = 1000
			if it, ok := b.shedItem(at(time.Hour)); !ok || it.ObjectID != tt.want {
				t.Fatalf("shedItem = %d, %v, want %d", it.ObjectID, ok, tt.want)
			}
		})
	}
}

// TestSecondSetKept checks that neither set is ever sold (#1040): the one
// the bot does not wear is kept (keepsForSet) and is no junk at any spot,
// while a chest of no set is.
func TestSecondSetKept(t *testing.T) {
	for _, tt := range []struct {
		name  string
		items []Item
		spot  int
	}{
		{"evasion worn, STR carried", append(setItems(501, evaChest, evaLegs, true), setItems(511, strChest, strLegs, false)...), -1},
		{"evasion worn at the deadly spot", append(setItems(501, evaChest, evaLegs, true), setItems(511, strChest, strLegs, false)...), spotDeadly},
		{"STR worn at the harmless spot", append(setItems(501, strChest, strLegs, true), setItems(511, evaChest, evaLegs, false)...), spotHarmless},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := newSecondSetBrain(t, append(tt.items, Item{ObjectID: 521, TemplateID: plainChest, Count: 1, BodySlot: bodyParts["chest"]})...)
			if tt.spot >= 0 {
				farm(b, tt.spot)
			}
			w := b.worn()
			junk := b.junk()
			for _, obj := range []int32{511, 512} {
				if it := b.world.Inventory.Items[obj]; !b.keepsForSet(it, &w) {
					t.Errorf("keepsForSet(%d) = false, want the unworn set kept", it.TemplateID)
				}
				if _, sold := junk[obj]; sold {
					t.Errorf("object %d is junk, want the unworn set kept", obj)
				}
			}
			if _, sold := junk[521]; !sold {
				t.Errorf("the plain chest is no junk; junk %v", junk)
			}
		})
	}
}

// TestSecondSetStash checks the bag against the warehouse (#1040): the set
// the bot carries whole and does not wear is what the half-speed stash
// deposits, so it stays in the bag under the half-speed band and goes to
// the warehouse (a look first while it is unknown) once the bot is slowed;
// a set it wears a piece of, or its only set, stays.
func TestSecondSetStash(t *testing.T) {
	now := at(time.Hour)
	spare := []WarehouseRow{{TemplateID: strChest, Count: 1, Object: 511}, {TemplateID: strLegs, Count: 1, Object: 512}}
	tests := []struct {
		name  string
		items []Item
		load  int32
		edit  func(b *Brain)
		want  []WarehouseRow
		look  bool
	}{
		{name: "under the band", items: setItems(511, strChest, strLegs, false), load: 60000},
		{name: "slowed", items: setItems(511, strChest, strLegs, false), load: 70000, want: spare},
		{name: "slowed, warehouse unknown", items: setItems(511, strChest, strLegs, false), load: 70000, edit: func(b *Brain) { b.wh.private = WarehouseStatus{} }, want: spare, look: true},
		{name: "a piece worn", items: []Item{
			{ObjectID: 511, TemplateID: strChest, Count: 1, BodySlot: bodyParts["chest"]},
			{ObjectID: 512, TemplateID: strLegs, Count: 1, BodySlot: bodyParts["legs"], Equipped: true},
		}, load: 70000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items := append(setItems(501, evaChest, evaLegs, true), adenaStack(5000))
			if tt.name == "a piece worn" {
				items = []Item{{ObjectID: 501, TemplateID: evaChest, Count: 1, BodySlot: bodyParts["chest"], Equipped: true}, adenaStack(5000)}
			}
			b := newSecondSetBrain(t, append(items, tt.items...)...)
			b.world.Self.Load, b.world.Self.MaxLoad = tt.load, 100000
			b.stashDue = true
			if tt.edit != nil {
				tt.edit(b)
			}
			b.queueStash(now)
			var got []WarehouseRow
			if b.wh.running {
				got = b.wh.req.Deposit
			}
			slices.SortFunc(got, func(x, y WarehouseRow) int { return int(x.Object - y.Object) })
			if !reflect.DeepEqual(got, tt.want) || b.wh.running && b.wh.req.Look != tt.look {
				t.Fatalf("stash deposit %+v look %v, want %+v look %v", got, b.wh.req.Look, tt.want, tt.look)
			}
		})
	}
}

// TestSecondSetFetch checks the withdrawal on a town visit (#1040): with
// the STR set stored and the evasion set worn, an arrival withdraws the
// STR set when the spot it farmed last values it higher, past the band, and
// the load stays under the half-speed band; not for a deadly spot, too
// heavy a bag, back at its spot or without the arrival. With its warehouse
// unknown it looks first and stays due for the withdrawal.
func TestSecondSetFetch(t *testing.T) {
	now := at(time.Hour)
	stored := []WarehouseItem{{ObjectID: 901, TemplateID: strChest, Count: 1}, {ObjectID: 902, TemplateID: strLegs, Count: 1}}
	fetch := []WarehouseRow{{TemplateID: strChest, Count: 1, Object: 901}, {TemplateID: strLegs, Count: 1, Object: 902}}
	tests := []struct {
		name    string
		spot    int
		edit    func(b *Brain)
		want    []WarehouseRow
		look    bool
		dueLeft bool
	}{
		{name: "harmless spot", spot: spotHarmless, want: fetch},
		{name: "deadly spot", spot: spotDeadly},
		{name: "no spot farmed yet", spot: -1},
		{name: "too heavy", spot: spotHarmless, edit: func(b *Brain) { b.world.Self.Load = 60000 }},
		{name: "back at its spot", spot: spotHarmless, edit: func(b *Brain) { b.spot = spotVisit{idx: spotHarmless, held: true, arrived: true} }},
		{name: "not due", spot: spotHarmless, edit: func(b *Brain) { b.gear.fetchDue = false }},
		{name: "warehouse unknown", spot: spotHarmless, edit: func(b *Brain) { b.wh.private = WarehouseStatus{} }, look: true, dueLeft: true},
		{name: "warehouse unknown, looked", spot: spotHarmless, edit: func(b *Brain) { b.wh.private, b.gear.fetchLooked = WarehouseStatus{}, true }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newSecondSetBrain(t, append(setItems(501, evaChest, evaLegs, true), adenaStack(5000))...)
			b.wh.private.Contents = slices.Clone(stored)
			b.world.Self.Load, b.world.Self.MaxLoad = 50000, 100000
			if tt.spot >= 0 {
				farm(b, tt.spot)
				b.setValuer()
				b.spot = spotVisit{}
			}
			b.townArrival()
			b.prep = townPrep{}
			if tt.edit != nil {
				tt.edit(b)
			}
			b.queueSetFetch(now)
			var got []WarehouseRow
			if b.wh.running {
				got = b.wh.req.Withdraw
				if b.wh.from != sourceSet {
					t.Fatalf("request from source %d, want sourceSet", b.wh.from)
				}
			}
			slices.SortFunc(got, func(x, y WarehouseRow) int { return int(x.Object - y.Object) })
			if !reflect.DeepEqual(got, tt.want) || b.wh.running != (tt.want != nil || tt.look) || b.wh.req.Look != tt.look {
				t.Fatalf("withdraw %+v (running %v, look %v), want %+v look %v", got, b.wh.running, b.wh.req.Look, tt.want, tt.look)
			}
			if b.gear.fetchDue != tt.dueLeft {
				t.Fatalf("fetchDue = %v, want %v", b.gear.fetchDue, tt.dueLeft)
			}
		})
	}
}
