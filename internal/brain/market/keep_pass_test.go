package market

import (
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The templates of the keep pass rig: a bow, its arrows and plain loot from
// keepLoot on, each worth 10 with a merchant.
const (
	keepBow   = int32(14)
	keepArrow = int32(17)
	keepLoot  = int32(8000)
	keepLoots = 12
)

// keepPassRig is a rig with a customer sale route, over a board whose buyer
// posts for the arrows and every loot template. next is the weapon the gear
// errand wears next and supply the extra supplies; reads counts how often each
// was asked for.
type keepPassRig struct {
	*rig
	next   botclient.Item
	supply map[int32]int32
	reads  struct{ next, supply int }
}

func newKeepPassRig(t *testing.T) *keepPassRig {
	t.Helper()
	dp := datapackOf()
	dp.Items[keepBow] = datapack.Item{ID: keepBow, Type: "Weapon", BodyPart: "lrhand", Kind: "BOW", Price: 1000, Soulshots: 1}
	dp.Items[keepArrow] = datapack.Item{ID: keepArrow, Type: "EtcItem", BodyPart: "lhand", Kind: "ARROW", Price: 2}
	dp.Prices[keepArrow] = 2
	for i := range int32(keepLoots) {
		dp.Items[keepLoot+i] = datapack.Item{ID: keepLoot + i, Price: 10, Weight: 1}
		dp.Prices[keepLoot+i] = 10
	}
	k := &keepPassRig{supply: map[int32]int32{}}
	k.rig = newRigDP(t, dp, func(p *botclient.Persona) {
		p.Supply.Extra = func(*botclient.World) map[int32]int32 { k.reads.supply++; return k.supply }
	})
	k.shop.Hooks().ShadowNext = func() botclient.Item { k.reads.next++; return k.next }
	reg := botclient.NewStoreRegistry([]Point{{}, {X: 100000}}, k.tm, 5, 150)
	k.cfg.Market = reg
	wants := make([]botclient.WantPiece, keepLoots+1)
	for i := range wants {
		item := keepArrow
		if i < keepLoots {
			item = keepLoot + int32(i)
		}
		wants[i].SetItem(item)
		wants[i].SetUnits(10)
		wants[i].SetPrice(1000)
	}
	reg.SetWants(0x10000e21, wants)
	return k
}

// TestKeepPassReadsOncePerLoop holds that the customer sale's loops over the bag
// ask for the weapon worn next and for the supplies once each, however many
// stacks they ask about, and that the next loop asks again: what changed in
// between is seen on the next decision (#1613).
func TestKeepPassReadsOncePerLoop(t *testing.T) {
	k := newKeepPassRig(t)
	bag := []botclient.Item{{ObjectID: 1, TemplateID: keepArrow, Count: 100}}
	for i := range int32(keepLoots) {
		bag = append(bag, botclient.Item{ObjectID: 100 + i, TemplateID: keepLoot + i, Count: 1})
	}
	k.w.Apply(botclient.ItemList{Items: bag}, t0)
	// The first tick notes every item: none is kept yet, so none is asked about.
	k.m.demandKeepTick(at(0))
	if len(k.m.hunt.kept) != keepLoots+1 {
		t.Fatalf("%d items kept for the buyer, want %d", len(k.m.hunt.kept), keepLoots+1)
	}
	used := keepLoot + 3
	for i, tt := range []struct {
		name string
		// change is what happens before the decision.
		change func()
		// own are the templates the bot keeps for its own use, whose time
		// so moves on; they go to no sale.
		own []int32
	}{
		{name: "nothing of its own", change: func() {}},
		{name: "a supply", change: func() { k.supply[used] = 5 }, own: []int32{used}},
		{name: "a bow worn next", change: func() { delete(k.supply, used); k.next = botclient.Item{ObjectID: 900, TemplateID: keepBow, Count: 1} }, own: []int32{keepArrow}},
		{name: "both gone", change: func() { k.next = botclient.Item{} }},
	} {
		tt.change()
		now := at(time.Duration(i+1) * demandCheck)
		before := maps.Clone(k.m.hunt.kept)
		k.reads.next, k.reads.supply = 0, 0
		k.m.demandKeepTick(now)
		if k.reads.next != 1 || k.reads.supply != 1 {
			t.Errorf("%s: the keep tick read the weapon worn next %d times and the supplies %d, want once each", tt.name, k.reads.next, k.reads.supply)
		}
		for id, since := range k.m.hunt.kept {
			want := before[id]
			if slices.Contains(tt.own, id) {
				want = now
			}
			if !since.Equal(want) {
				t.Errorf("%s: %d is kept since %v, want %v", tt.name, id, since, want)
			}
		}
		k.reads.next, k.reads.supply = 0, 0
		sale := k.m.saleItems()
		if k.reads.next != 1 || k.reads.supply != 1 {
			t.Errorf("%s: the sale list read the weapon worn next %d times and the supplies %d, want once each", tt.name, k.reads.next, k.reads.supply)
		}
		if len(sale) != keepLoots+1-len(tt.own) || slices.ContainsFunc(tt.own, func(id int32) bool { return slices.Contains(sale, id) }) {
			t.Errorf("%s: the sale list is %v, want every item but %v", tt.name, sale, tt.own)
		}
	}
}

// TestKeepPassLoopsAnswerAsItemByItem compares the keep tick and the sale list
// with the loops that ask what the bot keeps for its own use item by item, each
// on a fresh pass, over random bags, supplies and weapons worn next, one after
// another, so an answer kept from the decision before would show (#1613).
func TestKeepPassLoopsAnswerAsItemByItem(t *testing.T) {
	k := newKeepPassRig(t)
	m := k.m
	ownOne := func(id int32) bool { return m.keepsOwn(k.shop.KeepPass(), id) }
	rng := rand.New(rand.NewPCG(1613, 3))
	templates := []int32{keepBow, keepArrow}
	for i := range int32(keepLoots) {
		templates = append(templates, keepLoot+i)
	}
	var moved, stayed, sold, held int
	for trial := range 300 {
		bag := []botclient.Item{}
		for i := range rng.IntN(14) {
			bag = append(bag, botclient.Item{ObjectID: 100 + int32(i), TemplateID: templates[rng.IntN(len(templates))], Count: 1 + rng.Int32N(50)})
		}
		k.w.Apply(botclient.ItemList{Items: bag}, t0)
		k.next = botclient.Item{}
		if rng.IntN(2) == 0 {
			k.next = botclient.Item{ObjectID: 900, TemplateID: keepBow, Count: 1}
		}
		clear(k.supply)
		for range rng.IntN(4) {
			k.supply[templates[rng.IntN(len(templates))]] = 1
		}
		now := at(time.Duration(trial) * demandCheck)

		// The keep tick's answer item by item.
		want := map[int32]time.Time{}
		for _, it := range bag {
			id := it.TemplateID
			if m.buyerPrice(id, now) <= m.merchantPays(id) {
				continue
			}
			since, ok := m.hunt.kept[id]
			if !ok || ownOne(id) {
				want[id] = now
				if ok {
					moved++
				}
				continue
			}
			want[id] = since
			stayed++
		}
		m.demandKeepTick(now)
		if !maps.EqualFunc(m.hunt.kept, want, time.Time.Equal) {
			t.Fatalf("trial %d, bag %v, next %v, supplies %v: kept %v, item by item %v", trial, bag, k.next, k.supply, m.hunt.kept, want)
		}

		// The sale list's, as a set: the rig has no gear, which keeps nothing.
		var list []int32
		for _, it := range bag {
			if id := it.TemplateID; !ownOne(id) && !slices.Contains(list, id) {
				list = append(list, id)
				sold++
			} else if ownOne(id) {
				held++
			}
		}
		slices.Sort(list)
		got := m.saleItems()
		slices.Sort(got)
		if !slices.Equal(got, list) {
			t.Fatalf("trial %d, bag %v, next %v, supplies %v: sale list %v, item by item %v", trial, bag, k.next, k.supply, got, list)
		}
	}
	// Both answers came up in both loops.
	if moved == 0 || stayed == 0 || sold == 0 || held == 0 {
		t.Errorf("own use moved a time %d times and left it %d, sold %d and held %d, want each more than none", moved, stayed, sold, held)
	}
}
