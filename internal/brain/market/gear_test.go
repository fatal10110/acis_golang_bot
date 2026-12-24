package market

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
)

// worn is the shirt the bot wears: with it the gear plan has nothing left to buy.
func worn(r *rig) botclient.Item {
	return botclient.Item{ObjectID: 300, TemplateID: shirt, Count: 1, Equipped: true, BodySlot: r.tm.Gear()[shirt].Part()}
}

// TestMarketWantsGear lists what a visit looks for in budget order: the supplies tier,
// then the gear goal's piece.
func TestMarketWantsGear(t *testing.T) {
	r := newRig(t, nil, adena(10000), potions(50))
	r.useGear()
	want := []needs.Want{want(needs.TierSupplies, greater, 10), want(needs.TierGear, shirt, 1)}
	if got := r.m.marketWants(); !reflect.DeepEqual(got, want) {
		t.Fatalf("marketWants = %v, want %v", got, want)
	}
}

// TestMarketRowsGear buys one piece per slot of the goal, at or under its price cap (never
// above the merchant's), within the adena past the gear floor.
func TestMarketRowsGear(t *testing.T) {
	shirtRow := func(obj, price int32) botclient.StoreItem {
		return botclient.StoreItem{ObjectID: obj, TemplateID: shirt, Count: 1, Price: price, ReferencePrice: 2430}
	}
	tests := []struct {
		name  string
		adena int32
		items []botclient.StoreItem
		want  []botwire.StoreRow
	}{
		{name: "the cheapest shirt, one per slot", adena: 10000, items: []botclient.StoreItem{shirtRow(1, 2400), shirtRow(2, 2000)}, want: []botwire.StoreRow{{Object: 2, Count: 1, Price: 2000}}},
		{name: "never above the merchant's price", adena: 10000, items: []botclient.StoreItem{shirtRow(1, 2431)}},
		{name: "no adena past the gear floor", adena: 3000, items: []botclient.StoreItem{shirtRow(1, 2400)}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, nil, adena(tc.adena), potions(50), botclient.Item{ObjectID: 950, TemplateID: greater, Count: 10})
			r.useGear()
			if got := r.m.marketRows(listOf(seller, tc.adena, tc.items...)); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("marketRows = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestPeek reads the list of a sell store in sight into the listing cache when the bot
// wants nothing a visit would buy yet has an Expertise grade, adena past the reserve and no
// merchant gear that beats what it wears, once per PeekGap; the list makes a goal of a
// store-only piece, which the visit then buys.
func TestPeek(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig)
		want  bool
		// buys marks a visit that buys, so starts no peek gap.
		buys bool
	}{
		{name: "a store to peek at", want: true},
		{name: "peek gap running", setup: func(r *rig) { r.m.nextPeek = at(time.Minute) }},
		{name: "peek off", setup: func(r *rig) { r.p.Market.PeekGap = 0 }},
		{name: "no cache", setup: func(r *rig) { r.p.Market.ListingTTL = 0 }},
		{name: "no Expertise grade", setup: func(r *rig) { delete(r.w.Skills, botclient.ExpertiseSkill) }},
		{name: "no gear buying", setup: func(r *rig) { r.p.Gear.Buy = false }},
		{name: "a store the board lists", setup: func(r *rig) { r.publish(60, false, sellListing(seller, sellRow(skinTpl, 1, 5))) }},
		{name: "owner cooling down", setup: func(r *rig) { r.m.cooled[seller] = at(time.Hour) }},
		{name: "no adena past the reserve", setup: func(r *rig) {
			r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: adena(500)}}}, t0)
		}},
		{name: "a piece to buy: a visit, not a peek", want: true, buys: true, setup: func(r *rig) {
			r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: 300, TemplateID: shirt}}}}, t0)
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, nil, adena(10000), potions(50), botclient.Item{ObjectID: 950, TemplateID: greater, Count: 10})
			r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(10000), potions(50), {ObjectID: 950, TemplateID: greater, Count: 10}, worn(r)}}, t0)
			r.useGear()
			r.store(seller, 60, botclient.StoreTypeSell)
			if tc.setup != nil {
				tc.setup(r)
			}
			a, ok := r.rule(at(time.Second))
			if ok != tc.want || tc.want && a.Kind() != botclient.ActSelect {
				t.Fatalf("rule = %v %v, want a peek: %v", a.Kind(), ok, tc.want)
			}
			if peeked := !r.m.nextPeek.IsZero(); peeked == tc.buys && tc.want {
				t.Fatalf("nextPeek = %v, want a peek gap: %v", r.m.nextPeek, !tc.buys)
			}
			if tc.want && !tc.buys && !r.m.nextPeek.Equal(at(time.Second+r.p.Market.PeekGap)) {
				t.Fatalf("nextPeek = %v, want one PeekGap on", r.m.nextPeek)
			}
			// market_peeks_total counts the peek that started, and no visit that buys.
			wantPeeks := uint64(0)
			if tc.want && !tc.buys {
				wantPeeks = 1
			}
			if got := r.reg.Collect(at(time.Minute)).MarketPeeks; got != wantPeeks {
				t.Fatalf("peeks %d, want %d", got, wantPeeks)
			}
		})
	}
}

// TestPeekMakesAGoal reads a store-only piece's list, which the gear plan then buys.
func TestPeekMakesAGoal(t *testing.T) {
	r := newRig(t, nil, adena(10000), potions(50), botclient.Item{ObjectID: 950, TemplateID: greater, Count: 10})
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(10000), potions(50), {ObjectID: 950, TemplateID: greater, Count: 10}, worn(r)}}, t0)
	r.useGear()
	if goal, _ := r.gear.Goal(); len(goal) != 0 {
		t.Fatalf("goal = %v before the peek, want none", goal)
	}
	r.store(seller, 60, botclient.StoreTypeSell)
	r.rule(at(time.Second))
	r.target(seller, at(2*time.Second))
	r.rule(at(2 * time.Second))
	list := listOf(seller, 10000, botclient.StoreItem{ObjectID: 7, TemplateID: legs, Count: 1, Price: 6000, ReferencePrice: 5000})
	r.m.Event(list)
	r.m.Listing(list, at(3*time.Second))
	if goal, _ := r.gear.Goal(); !slices.Equal(goal, []int32{legs}) {
		t.Fatalf("goal = %v after the peek, want the store-only legs", goal)
	}
	a, ok := r.rule(at(3 * time.Second))
	want := buyPayload(seller, botwire.StoreRow{Object: 7, Count: 1, Price: 6000})
	if !ok || a.Kind() != botclient.ActStoreBuy || !reflect.DeepEqual(a.Payload(), want) {
		t.Fatalf("after the peek: %v %v %x, want the legs bought %x", a.Kind(), ok, a.Payload(), want)
	}
}
