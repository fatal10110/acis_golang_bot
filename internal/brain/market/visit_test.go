package market

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestVisit walks a bot short of Greater Healing Potions into range of a sell store
// before it clicks, opens the store's list with a second click, buys the rows under the
// price cap, cheapest first, with one request, and leaves the store alone afterwards.
func TestVisit(t *testing.T) {
	r := newRig(t, nil, adena(10000), potions(50))
	// The leg to a stand point is the visitor's CloseIn (errand's tests); with no navigation
	// here every straight line is open and the click goes out from where the bot stands.
	r.store(seller, 60, botclient.StoreTypeSell)
	if a, ok := r.rule(at(2 * time.Second)); !ok || a.Kind() != botclient.ActSelect || a.Object() != seller {
		t.Fatalf("in range: %v %v, want the selection", a.Kind(), ok)
	}
	r.target(seller, at(3*time.Second))
	if a, ok := r.rule(at(3 * time.Second)); !ok || a.Kind() != botclient.ActTalk {
		t.Fatalf("selected: %v %v, want the second click", a.Kind(), ok)
	}
	if a, ok := r.rule(at(4 * time.Second)); !ok || a.Kind() != 0 {
		t.Fatalf("waiting for the list: %v %v, want the turn held", a.Kind(), ok)
	}
	list := listOf(seller, 10000, greaterRow(901, 20, 450, 300), greaterRow(902, 5, 460, 300), greaterRow(900, 4, 400, 300))
	r.m.Event(list)
	// 9000 adena past the reserve: the 4 at 400, then 6 of the 20 at 450; the row at 460 is
	// above 1.5 x the reference price.
	a, ok := r.rule(at(5 * time.Second))
	want := buyPayload(seller, botwire.StoreRow{Object: 900, Count: 4, Price: 400}, botwire.StoreRow{Object: 901, Count: 6, Price: 450})
	if !ok || a.Kind() != botclient.ActStoreBuy || !reflect.DeepEqual(a.Payload(), want) {
		t.Fatalf("list read: %v %v %x, want the purchase %x", a.Kind(), ok, a.Payload(), want)
	}
	r.m.Event(list)
	if a, ok := r.rule(at(6 * time.Second)); !ok || a.Kind() != 0 {
		t.Fatalf("the list again: %v %v, want no second request", a.Kind(), ok)
	}
	r.m.Event(botclient.InventoryUpdate{})
	if _, ok := r.rule(at(7 * time.Second)); ok || r.m.Active() {
		t.Fatalf("bought: visit running %v, want it over", r.m.Active())
	}
	if got, want := r.m.cooled[seller], at(7*time.Second+r.p.Market.Cooldown); !got.Equal(want) {
		t.Fatalf("cooled until %v, want %v", got, want)
	}
	if want := []botclient.ActionKind{botclient.ActSelect, botclient.ActTalk, botclient.ActStoreBuy}; !reflect.DeepEqual(r.kinds(), want) {
		t.Fatalf("frames %v, want %v", r.kinds(), want)
	}
}

// TestVisitUnanswered leaves a store alone for MarketPolicy.Cooldown after a visit whose
// list never came, and visits it again once cooled.
func TestVisitUnanswered(t *testing.T) {
	r := newRig(t, nil, adena(10000), potions(50))
	r.store(seller, 60, botclient.StoreTypeSell)
	cool := r.p.Market.Cooldown
	steps := []struct {
		name string
		at   time.Duration
		kind botclient.ActionKind
		ok   bool
	}{
		{"select", time.Second, botclient.ActSelect, true},
		{"click", 2 * time.Second, botclient.ActTalk, true},
		{"wait for the list", 2*time.Second + ReplyWait - time.Millisecond, 0, true},
		{"no list: the visit ends", 2*time.Second + ReplyWait, 0, false},
		{"cooling down", 2*time.Second + ReplyWait + cool - time.Second, 0, false},
		{"cooled: visited again", 2*time.Second + ReplyWait + cool, botclient.ActTalk, true},
	}
	for _, s := range steps {
		if s.name == "click" {
			r.target(seller, at(s.at))
		}
		if a, ok := r.rule(at(s.at)); ok != s.ok || a.Kind() != s.kind {
			t.Fatalf("%s: %v %v, want %v %v", s.name, a.Kind(), ok, s.kind, s.ok)
		}
	}
}

// TestVisitLost ends a visit whose store closed, or whose owner died, before the list
// came, and not one that closed on a purchase in flight (a store that closes while a trade
// is in flight sold out to it).
func TestVisitLost(t *testing.T) {
	for _, tc := range []struct {
		name string
		step step
		gave bool
	}{
		{"closed before the list", stepAsked, true},
		{"closed on a purchase", stepBuying, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, nil, adena(10000), potions(50))
			r.store(seller, 60, botclient.StoreTypeSell)
			r.m.begin(seller, Point{})
			r.m.v.step, r.m.v.waitUntil = tc.step, at(time.Hour)
			r.store(seller, 60, 0) // the store closes
			if _, ok := r.rule(at(time.Second)); ok || r.m.Active() {
				t.Fatalf("a closed store: visit running %v, want it over", r.m.Active())
			}
			if got := r.gaveUp(); (len(got) == 1) != tc.gave {
				t.Errorf("give-ups %v, want one: %v", got, tc.gave)
			}
		})
	}
}

// TestVisitStart checks which stores a visit starts at.
func TestVisitStart(t *testing.T) {
	tests := []struct {
		name  string
		items []botclient.Item
		setup func(r *rig)
		want  bool
	}{
		{name: "sell store", want: true},
		{name: "package store", setup: func(r *rig) { r.store(seller, 600, 8) }},
		{name: "buy store", setup: func(r *rig) { r.store(seller, 600, botclient.StoreTypeBuy) }},
		{name: "flagged owner", setup: func(r *rig) { r.w.Apply(botclient.RelationChanged{ObjectID: seller, PvPFlag: 1}, t0) }},
		{name: "karma owner", setup: func(r *rig) { r.w.Apply(botclient.RelationChanged{ObjectID: seller, Karma: 50}, t0) }},
		{name: "attackable without force, kept across CharInfo", setup: func(r *rig) {
			r.w.Apply(botclient.RelationChanged{ObjectID: seller, AutoAttackable: true}, t0)
			r.store(seller, 600, botclient.StoreTypeSell)
		}},
		{name: "dead owner", setup: func(r *rig) {
			r.w.Apply(botclient.CharInfo{ObjectID: seller, Pos: Point{X: 600}, StoreType: botclient.StoreTypeSell, Dead: true}, t0)
		}},
		{name: "owner cooling down", setup: func(r *rig) { r.m.cooled[seller] = at(time.Minute) }},
		{name: "nothing wanted", items: []botclient.Item{adena(10000), potions(50), {ObjectID: 950, TemplateID: greater, Count: 3}}},
		{name: "no adena past the reserve", items: []botclient.Item{adena(1000), potions(50)}},
		{name: "store buying off", setup: func(r *rig) { r.p.Market.MaxOverReference = 0 }},
		{name: "no travel map", setup: func(r *rig) { r.cfg.Travel = nil }},
		{name: "no visitor", setup: func(r *rig) { r.m.d.Visitor = nil }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			items := tc.items
			if items == nil {
				items = []botclient.Item{adena(10000), potions(50)}
			}
			r := newRig(t, nil, items...)
			r.store(seller, 600, botclient.StoreTypeSell)
			if tc.setup != nil {
				tc.setup(r)
			}
			if _, got := r.rule(at(time.Second)); got != tc.want {
				t.Fatalf("a visit matched = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestVisitCombat leaves a bot in combat alone.
func TestVisitCombat(t *testing.T) {
	r := newRig(t, nil, adena(10000), potions(50))
	r.store(seller, 60, botclient.StoreTypeSell)
	r.w.Self.InCombat = true
	if _, ok := r.rule(at(time.Second)); ok || r.m.Active() {
		t.Fatalf("in combat: a visit started")
	}
}

// TestVisitClicks gives a visit up after visitClicks selections and talks, and a sitting
// bot stands first.
func TestVisitClicks(t *testing.T) {
	r := newRig(t, nil, adena(10000), potions(50))
	r.store(seller, 60, botclient.StoreTypeSell)
	r.m.begin(seller, Point{})
	r.w.Self.Sitting = true
	if _, ok := r.rule(at(time.Second)); ok {
		t.Fatal("sitting with no stand toggle: want the turn left")
	}
	r.m.d.Stand = func(time.Time) Action { var a Action; a.SetKind(botclient.ActSitStand); return a }
	if a, ok := r.rule(at(time.Second)); !ok || a.Kind() != botclient.ActSitStand {
		t.Fatalf("sitting: %v %v, want the toggle", a.Kind(), ok)
	}
	r.w.Self.Sitting = false
	r.m.v.clicks = visitClicks
	if _, ok := r.rule(at(2 * time.Second)); ok || r.m.Active() {
		t.Fatal("clicks spent: want the visit given up")
	}
}

// TestMarketRows checks the rows a store window buys: the price caps, the budget and
// package stores.
func TestMarketRows(t *testing.T) {
	tests := []struct {
		name   string
		potion int32 // Lesser Healing Potions carried
		adena  int32
		list   botclient.PrivateStoreListSell
		want   []botwire.StoreRow
	}{
		{
			name: "at most 1.5 x the reference price", potion: 50, adena: 10000,
			list: listOf(seller, 0, greaterRow(1, 10, 451, 300), greaterRow(2, 2, 450, 300)),
			want: []botwire.StoreRow{{Object: 2, Count: 2, Price: 450}},
		},
		{
			name: "the travel map's reference price for a row without one", potion: 50, adena: 10000,
			list: listOf(seller, 0, greaterRow(1, 10, 460, 0), greaterRow(2, 3, 440, 0)),
			want: []botwire.StoreRow{{Object: 2, Count: 3, Price: 440}},
		},
		{
			// 1.5 x 100 would allow 150; the grocer sells at 103.
			name: "never above a spawned merchant's price", potion: 0, adena: 100000,
			list: listOf(seller, 0, lesserRow(1, 50, 104), lesserRow(2, 20, 103), lesserRow(3, 10, 90)),
			want: []botwire.StoreRow{{Object: 3, Count: 10, Price: 90}, {Object: 2, Count: 20, Price: 103}},
		},
		{
			name: "no price known", potion: 50, adena: 10000,
			list: listOf(seller, 0, botclient.StoreItem{ObjectID: 1, TemplateID: 5000, Count: 1, Price: 1}),
		},
		{
			// 2000 past the 1000 reserve: 5 at 400.
			name: "within the budget", potion: 50, adena: 3000,
			list: listOf(seller, 0, greaterRow(1, 10, 400, 300)),
			want: []botwire.StoreRow{{Object: 1, Count: 5, Price: 400}},
		},
		{
			name: "nothing past the reserve", potion: 50, adena: 1399,
			list: listOf(seller, 0, greaterRow(1, 10, 400, 300)),
		},
		{
			// In the supplies' order (Extra by template id): 5000 past the reserve buys the 40
			// Lesser Healing Potions wanted at 100 (4000), then 2 Greater ones at 400.
			name: "the budget spent in the supplies' order", potion: 10, adena: 6000,
			list: listOf(seller, 0, greaterRow(1, 10, 400, 300), lesserRow(2, 50, 100)),
			want: []botwire.StoreRow{{Object: 2, Count: 40, Price: 100}, {Object: 1, Count: 2, Price: 400}},
		},
		{
			name: "a package store sells only whole", potion: 50, adena: 10000,
			list: botclient.PrivateStoreListSell{Packaged: true, Items: []botclient.StoreItem{greaterRow(1, 10, 300, 300)}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			items := []botclient.Item{adena(tc.adena)}
			if tc.potion > 0 {
				items = append(items, potions(tc.potion))
			}
			r := newRig(t, nil, items...)
			tc.list.OwnerID, tc.list.BuyerAdena = seller, tc.adena
			if got := r.m.marketRows(tc.list); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("marketRows = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestStoreUnits counts a Greater CP Potion as several CP Potions of the CP want and no
// template as another's.
func TestStoreUnits(t *testing.T) {
	const greaterCP = int32(5592)
	for _, tc := range []struct {
		item, id, want int32
	}{
		{lesser, lesser, 1},
		{lesser, greater, 0},
		{itemCPPotion, itemCPPotion, 1},
		{itemCPPotion, greaterCP, 4},
		{itemCPPotion, lesser, 0},
	} {
		if got := storeUnits(tc.item, tc.id); got != tc.want {
			t.Errorf("storeUnits(%d, %d) = %d, want %d", tc.item, tc.id, got, tc.want)
		}
	}
}
