package market

import (
	"reflect"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestOfferCap holds what a want pays for one unit: its own Most first; for the chain,
// workshop and project tiers the price cap and at most the reference price (D57 Q3, never
// MaxOverReference past it); else the price cap, MaxOverReference percent of the reference
// price. Nothing is known without a price.
func TestOfferCap(t *testing.T) {
	r := newRig(t, nil, adena(10000))
	over := int64(r.p.Market.MaxOverReference)
	tests := []struct {
		name   string
		w      needs.Want
		id     int32
		ref    int32
		want   int64
		wantOK bool
	}{
		{name: "its own most", w: needs.Want{Row: needs.Row{Item: greater, Count: 1}, Tier: needs.TierWorkshop, Most: 500}, id: greater, ref: 300, want: 500, wantOK: true},
		{name: "supplies: over the reference", w: want(needs.TierSupplies, greater, 1), id: greater, ref: 300, want: 300 * over / 100, wantOK: true},
		{name: "gear: over the reference", w: want(needs.TierGear, greater, 1), id: greater, ref: 300, want: 300 * over / 100, wantOK: true},
		{name: "chain: at the reference", w: want(needs.TierChain, greater, 1), id: greater, ref: 300, want: 300, wantOK: true},
		{name: "workshop: at the reference", w: want(needs.TierWorkshop, greater, 1), id: greater, ref: 300, want: 300, wantOK: true},
		{name: "project: at the reference", w: want(needs.TierProject, greater, 1), id: greater, ref: 300, want: 300, wantOK: true},
		{name: "chain: the travel map's reference", w: want(needs.TierChain, greater, 1), id: greater, want: 300, wantOK: true},
		{name: "chain: never above a merchant's price", w: want(needs.TierChain, lesser, 1), id: lesser, ref: 100, want: 100, wantOK: true},
		{name: "supplies: never above a merchant's price", w: want(needs.TierSupplies, lesser, 1), id: lesser, ref: 100, want: 103, wantOK: true},
		{name: "chain: no price known", w: want(needs.TierChain, 5000, 1), id: 5000},
		{name: "supplies: no price known", w: want(needs.TierSupplies, 5000, 1), id: 5000},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := r.m.offerCap(tc.w, tc.id, tc.ref)
			if ok != tc.wantOK || ok && got != tc.want {
				t.Fatalf("offerCap = %d %v, want %d %v", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

// TestExchangeStoreWants wants the store-bought gear of an exchange offer a unit at a time,
// one want a template, and the missing crystals, none for a crystal not short.
func TestExchangeStoreWants(t *testing.T) {
	o := multisell.Offer{Store: []int32{shirt, shirt, legs}, Short: [2]int64{3, 0}}
	want := []needs.Want{want(needs.TierGear, shirt, 2), want(needs.TierGear, legs, 1), want(needs.TierGear, botclient.CrystalD, 3)}
	if got := exchangeStoreWants(&o); !reflect.DeepEqual(got, want) {
		t.Fatalf("exchangeStoreWants = %v, want %v", got, want)
	}
	o = multisell.Offer{Short: [2]int64{0, 1 << 40}}
	if got := exchangeStoreWants(&o); len(got) != 1 || got[0].Item != botclient.CrystalC || got[0].Count != 1<<31-1 {
		t.Fatalf("exchangeStoreWants = %v, want the Crystal C capped to an int32", got)
	}
	if got := exchangeStoreWants(&multisell.Offer{}); got != nil {
		t.Fatalf("exchangeStoreWants of an offer with nothing missing = %v, want none", got)
	}
}

// TestMarketRowsProject buys the project tier's lacks within the project's share of the
// adena, the hook's answer: a share of 900 pays 3 of the 300 each; without the hook the
// project has no share and nothing is bought.
func TestMarketRowsProject(t *testing.T) {
	list := listOf(seller, 100000, greaterRow(1, 10, 300, 300))
	for _, tc := range []struct {
		name  string
		share func(left int64) int64
		want  []botwire.StoreRow
	}{
		{name: "the share pays three", share: func(int64) int64 { return 900 }, want: []botwire.StoreRow{{Object: 1, Count: 3, Price: 300}}},
		{name: "the share is the adena left past the floor", share: func(left int64) int64 { return left }, want: []botwire.StoreRow{{Object: 1, Count: 10, Price: 300}}},
		{name: "no share", share: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, func(p *botclient.Persona) { p.Supply.Extra = nil }, adena(100000))
			r.m.d.Hooks.ProjectLacks = func(sold bool) []needs.Row {
				if sold {
					return nil
				}
				return []needs.Row{{Item: greater, Count: 10}}
			}
			r.m.d.Hooks.ProjectShare = tc.share
			if got := r.m.marketRows(list); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("marketRows = %v, want %v", got, tc.want)
			}
		})
	}
}

// The armor set of TestMarketRowsPlannedSet: a chest, legs and head the grocer
// sells, the bot wearing an old shirt and pants.
const (
	setChest = int32(91001)
	setLegs  = int32(91002)
	setHead  = int32(91003)
	oldShirt = int32(91020)
	oldPants = int32(91021)
)

// newSetRig is a rig whose grocer sells the armor set, the bot wearing the old pieces,
// carrying adena and playing the gear that wears a shield and buys the set.
func newSetRig(t *testing.T, adenaN int32) *rig {
	t.Helper()
	dp := datapackOf()
	piece := func(id int32, part, kind string, price int32, pdef float64) {
		dp.Items[id] = datapack.Item{ID: id, Type: "Armor", BodyPart: part, Kind: kind, Price: price, Weight: 1, Stats: datapack.Stats{PDef: pdef}}
		dp.Prices[id] = price
	}
	piece(setChest, "chest", "LIGHT", 1000, 30)
	piece(setLegs, "legs", "LIGHT", 800, 20)
	piece(setHead, "head", "", 500, 10)
	piece(oldShirt, "chest", "LIGHT", 100, 10)
	piece(oldPants, "legs", "LIGHT", 100, 6)
	dp.BuyLists = []datapack.BuyList{{ID: 14, NPCID: grocer, Products: []datapack.Product{
		{ItemID: setChest, Price: 1000}, {ItemID: setLegs, Price: 800}, {ItemID: setHead, Price: 500},
	}}}
	dp.ArmorSets = map[int32]datapack.ArmorSet{setChest: {Name: "S", Chest: setChest, Legs: setLegs, Head: setHead}}
	r := newRigDP(t, dp, func(p *botclient.Persona) { p.Supply.Extra = nil }, adena(adenaN))
	part := func(id int32) int32 { return r.tm.Gear()[id].Part() }
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{
		adena(adenaN),
		{ObjectID: 11, TemplateID: oldShirt, Count: 1, Equipped: true, BodySlot: part(oldShirt)},
		{ObjectID: 12, TemplateID: oldPants, Count: 1, Equipped: true, BodySlot: part(oldPants)},
	}}, t0)
	r.useGear()
	r.p.Gear.SetBonus = 1
	return r
}

// TestMarketRowsPlannedSet buys a piece of the planned set (the gear's Goal) only with the
// rest of the set still paid at its base prices: the reserve of the planned set's other
// pieces, which each piece bought lowers.
func TestMarketRowsPlannedSet(t *testing.T) {
	const keep = 1000 // GearPolicy.KeepAdena, the gear tier's floor
	const money = keep + 2300
	set := []int32{setChest, setLegs, setHead}
	row := func(obj, id, count, price int32) botclient.StoreItem {
		return botclient.StoreItem{ObjectID: obj, TemplateID: id, Count: count, Price: price, ReferencePrice: price}
	}
	probe := newSetRig(t, money)
	goal, planned := probe.gear.Goal()
	if slices.Sort(goal); !slices.Equal(goal, slices.Sorted(slices.Values(set))) || len(planned) != len(set) {
		t.Fatalf("Goal = %v, set %v, want the set %v", goal, planned, set)
	}
	legs := []botclient.StoreItem{row(1, setLegs, 1, 800)}
	tests := []struct {
		name  string
		buyer int32
		items []botclient.StoreItem
		want  []botwire.StoreRow
	}{
		{name: "the piece with the rest paid", buyer: money, items: legs, want: []botwire.StoreRow{{Object: 1, Count: 1, Price: 800}}},
		{name: "the rest not paid", buyer: money - 1, items: legs},
		{
			// The goal's order: the chest, the legs, the head.
			name: "the whole set, each piece bought lowering the rest", buyer: money,
			items: []botclient.StoreItem{row(1, setLegs, 1, 800), row(2, setHead, 1, 500), row(3, setChest, 1, 1000)},
			want:  []botwire.StoreRow{{Object: 3, Count: 1, Price: 1000}, {Object: 1, Count: 1, Price: 800}, {Object: 2, Count: 1, Price: 500}},
		},
		{name: "a set piece above the base price", buyer: money + 1000, items: []botclient.StoreItem{row(1, setLegs, 1, 801)}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newSetRig(t, money)
			got := r.m.marketRows(listOf(seller, tc.buyer, tc.items...))
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("marketRows = %v, want %v", got, tc.want)
			}
		})
	}
}
