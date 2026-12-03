package botclient

import (
	"context"
	"maps"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The ledger fixture: Soulshot D (recipe 20, scroll 1804) as shotRecipes
// ships it, spoiled from Turek War Hound; a product of two materials (one a
// drop) whose recipe a workshop learns; two recipes making each other; a
// set piece only monsters drop or spoil.
const (
	ldScroll1804         int32 = 1804
	ldTurek              int32 = 20494
	ldProduct, ldMatA    int32 = 9701, 9702
	ldMatB, ldRecipe     int32 = 9703, 9711
	ldScroll             int32 = 9712
	ldCycleX, ldCycleY   int32 = 9801, 9802
	ldRecipeX, ldRecipeY int32 = 9811, 9812
	ldScrollX, ldScrollY int32 = 9821, 9822
	ldSetLegs            int32 = 9901
	ldOrcNPC, ldBugNPC   int32 = 20001, 20002
	ldDropNPC            int32 = 20100
)

func ledgerTravel() *TravelMap {
	recipes := maps.Clone(shotRecipes)
	recipes[ldRecipe] = datapack.Recipe{
		ID: ldRecipe, ScrollID: ldScroll, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: ldMatA, Count: 2}, {ItemID: ldMatB, Count: 1}}, Product: datapack.Ingredient{ItemID: ldProduct, Count: 1},
	}
	recipes[ldRecipeX] = datapack.Recipe{
		ID: ldRecipeX, ScrollID: ldScrollX, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: ldCycleY, Count: 1}}, Product: datapack.Ingredient{ItemID: ldCycleX, Count: 1},
	}
	recipes[ldRecipeY] = datapack.Recipe{
		ID: ldRecipeY, ScrollID: ldScrollY, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: ldCycleX, Count: 1}}, Product: datapack.Ingredient{ItemID: ldCycleY, Count: 1},
	}
	return &TravelMap{
		recipes: recipes, craftItems: indexCraftItems(recipes),
		prices: map[int32]int32{
			soulshotD: 10, soulOre: 30, crystalD: 600, ldScroll1804: 5000, ldProduct: 900, ldMatA: 40, ldMatB: 70, ldSetLegs: 20000,
			ldCycleX: 100, ldCycleY: 200,
		},
		spawnedSold: map[int32]bool{soulOre: true},
		drops: map[int32][]itemDrop{
			ldTurek:   {{item: ldScroll1804, each: 0.02, spoil: true}},
			ldOrcNPC:  {{item: ldSetLegs, each: 0.001}},
			ldBugNPC:  {{item: ldSetLegs, each: 0.01, spoil: true}},
			ldDropNPC: {{item: ldMatB, each: 0.5}},
		},
	}
}

// shots asks for one craft's batch of Soulshot D at 15 a shot.
func shots(customer int32) marketDemand {
	return marketDemand{customer: customer, demandPiece: demandPiece{item: soulshotD, most: 15, pays: 15, recipe: 20, units: 156}}
}

// TestLedgerBuild (DH3): the ledger sums the posted demand, takes the
// supply off and follows what is left to its source.
func TestLedgerBuild(t *testing.T) {
	soulOreRow := func(units int64) LedgerItem {
		return LedgerItem{Item: soulOre, Source: SourceBought, Customers: 3, Units: units, Outstanding: units, Worth: 30}
	}
	crystalRow := func(units int64) LedgerItem {
		return LedgerItem{Item: crystalD, Source: SourceCrystallized, Customers: 3, Units: units, Outstanding: units, Worth: 600}
	}
	scrollRow := func(worth int64) LedgerItem {
		return LedgerItem{Item: ldScroll1804, Source: SourceSpoiled, Customers: 3, Units: 1, Outstanding: 1, Worth: worth, Monsters: []int32{ldTurek}}
	}
	threeCustomers := marketView{demand: []marketDemand{shots(1), shots(2), shots(3)}}
	tests := []struct {
		name string
		in   ledgerInput
		want []LedgerItem
	}{
		{
			// Three fighters ask for 156 shots each; no workshop learned
			// recipe 20: its scroll is wanted at 468 x 15, Crystal D is
			// crystallized and Soul Ore bought, so neither is hunted.
			name: "Soulshot D, no learned workshop",
			in:   ledgerInput{marketView: threeCustomers},
			want: []LedgerItem{
				{Item: soulshotD, Source: SourceCrafted, Customers: 3, Units: 468, Outstanding: 468, Worth: 15, Hunt: 15, Recipe: 20},
				scrollRow(468 * 15), soulOreRow(9), crystalRow(3),
			},
		},
		{
			// A sell store lists 100 shots: 368 are left, still three crafts.
			name: "listing of 100 shots",
			in: ledgerInput{marketView: marketView{
				demand:   threeCustomers.demand,
				listings: []marketListing{{owner: 50, sell: []marketSellRow{{item: soulshotD, count: 100, price: 12}}}},
			}},
			want: []LedgerItem{
				{Item: soulshotD, Source: SourceCrafted, Customers: 3, Units: 468, Supply: 100, Outstanding: 368, Worth: 15, Hunt: 15, Recipe: 20},
				scrollRow(368 * 15), soulOreRow(9), crystalRow(3),
			},
		},
		{
			// The workshops hold 50, a finder one more on its way: 317
			// left. A workshop learned recipe 20: no scroll is wanted.
			name: "stock, a found claim and a learned recipe",
			in: ledgerInput{
				marketView: marketView{
					demand: threeCustomers.demand,
					claims: []wantClaim{{bot: 60, item: soulshotD, found: true}, {bot: 61, item: soulshotD}},
					roster: []rosterEntry{{owner: 70, createItem: 2, book: []int32{20}}},
				},
				stock: map[int32]int64{soulshotD: 50},
			},
			want: []LedgerItem{
				{Item: soulshotD, Source: SourceCrafted, Customers: 3, Units: 468, Supply: 51, Outstanding: 417, Worth: 15, Hunt: 15, Recipe: 20},
				soulOreRow(9), crystalRow(3),
			},
		},
		{
			// The learned recipe's chain lacks only material B: the stock
			// holds one product and the A of two crafts.
			name: "learned recipe, lacking materials only",
			in: ledgerInput{
				marketView: marketView{
					demand: []marketDemand{{customer: 1, demandPiece: demandPiece{item: ldProduct, most: 1000, pays: 1000, recipe: ldRecipe, units: 3}}},
					roster: []rosterEntry{{owner: 70, createItem: 1, book: []int32{ldRecipe}}},
				},
				stock: map[int32]int64{ldProduct: 1, ldMatA: 4},
			},
			want: []LedgerItem{
				{Item: ldProduct, Source: SourceCrafted, Customers: 1, Units: 3, Supply: 1, Outstanding: 2, Worth: 1000, Hunt: 1000, Recipe: ldRecipe},
				{Item: ldMatB, Source: SourceDropped, Customers: 1, Units: 2, Outstanding: 2, Worth: 70, Monsters: []int32{ldDropNPC}},
			},
		},
		{
			// A next-grade set piece only monsters give maps to them.
			name: "drop-only set piece",
			in:   ledgerInput{grade: []marketGrade{{customer: 7, gradePiece: gradePiece{item: ldSetLegs, most: 20000, pays: 5000}}}},
			want: []LedgerItem{
				{Item: ldSetLegs, Source: SourceDropped, Customers: 1, Units: 1, Outstanding: 1, Worth: 20000, Hunt: 5000, Monsters: []int32{ldOrcNPC, ldBugNPC}},
			},
		},
		{
			// X is made of Y and Y of X: the chain stops at X.
			name: "cycle",
			in:   ledgerInput{marketView: marketView{demand: []marketDemand{{customer: 1, demandPiece: demandPiece{item: ldCycleX, most: 300, pays: 300, units: 1}}}}},
			want: []LedgerItem{
				{Item: ldCycleX, Source: SourceCrafted, Customers: 1, Units: 1, Outstanding: 1, Worth: 300, Hunt: 300, Recipe: ldRecipeX},
				{Item: ldScrollX, Source: SourceNone, Customers: 1, Units: 1, Outstanding: 1, Worth: 300},
				{Item: ldCycleY, Source: SourceCrafted, Customers: 1, Units: 1, Outstanding: 1, Worth: 200, Recipe: ldRecipeY},
				{Item: ldScrollY, Source: SourceNone, Customers: 1, Units: 1, Outstanding: 1, Worth: 200},
			},
		},
		{
			// A project's ingredient and a workshop's want of one item add
			// up, at the highest price posted.
			name: "wants and projects",
			in: ledgerInput{
				marketView: marketView{wants: []marketWant{{owner: 70, wantPiece: wantPiece{item: ldMatB, units: 1, price: 90}}}},
				projects:   []marketWant{{owner: 8, wantPiece: wantPiece{item: ldMatB, units: 4}}},
			},
			want: []LedgerItem{
				{Item: ldMatB, Source: SourceDropped, Customers: 2, Units: 5, Outstanding: 5, Worth: 90, Hunt: 90, Monsters: []int32{ldDropNPC}},
			},
		},
		{name: "empty board"},
	}
	ix := newLedgerIndex(ledgerTravel())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := buildLedger(&tt.in, ix, t0)
			if !l.Built.Equal(t0) {
				t.Errorf("built %v, want %v", l.Built, t0)
			}
			got := make(map[int32]LedgerItem)
			for _, it := range l.Items {
				got[it.Item] = it
				if at, ok := l.Item(it.Item); !ok || !reflect.DeepEqual(at, it) {
					t.Errorf("Item(%d) = %+v, %v", it.Item, at, ok)
				}
			}
			want := make(map[int32]LedgerItem)
			for _, it := range tt.want {
				want[it.Item] = it
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("ledger:\n got %+v\nwant %+v", l.Items, tt.want)
			}
			for i := 1; i < len(l.Items); i++ {
				x, y := l.Items[i-1], l.Items[i]
				if x.Outstanding*x.Worth < y.Outstanding*y.Worth || x.Outstanding*x.Worth == y.Outstanding*y.Worth && x.Item > y.Item {
					t.Errorf("items out of order at %d: %+v before %+v", i, x, y)
				}
			}
		})
	}
	var none *Ledger
	if _, ok := none.Item(soulshotD); ok {
		t.Error("a nil ledger holds an item")
	}
}

// TestLedgerRun (DH3): the ledger goroutine builds at once and then once a
// demandGap on the clock, not on a board change, and returns when its
// context ends.
func TestLedgerRun(t *testing.T) {
	r := NewStoreRegistry(nil, ledgerTravel(), 5, 150)
	if r.Ledger() != nil {
		t.Fatal("a ledger before the goroutine ran")
	}
	clk := newFakeClock(t0)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.RunLedger(ctx, clk)
	}()
	<-clk.armed
	first := r.Ledger()
	if first == nil || !first.Built.Equal(t0) || len(first.Items) != 0 {
		t.Fatalf("first ledger %+v, want an empty one built at %v", first, t0)
	}
	r.setDemand(1, []demandPiece{shots(1).demandPiece})
	r.setDemand(2, []demandPiece{shots(2).demandPiece})
	clk.Advance(demandGap - time.Second)
	if r.Ledger() != first {
		t.Fatal("rebuilt on a board change before demandGap")
	}
	clk.Advance(time.Second)
	<-clk.armed
	l := r.Ledger()
	if l == first || !l.Built.Equal(t0.Add(demandGap)) {
		t.Fatalf("ledger built %v, want a new one at %v", l.Built, t0.Add(demandGap))
	}
	if it, ok := l.Item(soulshotD); !ok || it.Units != 312 || it.Customers != 2 {
		t.Errorf("Soulshot D %+v, %v: want 312 units of 2 customers", it, ok)
	}
	cancel()
	<-done
	if r.Ledger() != l {
		t.Error("ledger changed after the goroutine stopped")
	}
	var none *StoreRegistry
	if none.Ledger() != nil {
		t.Error("no registry has a ledger")
	}
}

// TestLedgerBoard (DH3): the ledger-only pieces reach the ledger's input,
// never a brain's view nor its version, and go with the bot.
func TestLedgerBoard(t *testing.T) {
	r := NewStoreRegistry(nil, nil, 5, 150)
	r.setDemand(1, []demandPiece{shots(1).demandPiece})
	v0, _ := r.snapshot(0, t0)
	r.setNextGrade(1, []gradePiece{{item: ldSetLegs, most: 20000, pays: 100}})
	r.setProjects(2, []wantPiece{{item: ldMatB, units: 4, price: 70}})
	r.setStock(3, []stockCount{{item: ldMatA, count: 5}})
	r.setStock(4, []stockCount{{item: ldMatA, count: 2}, {item: ldMatB, count: 1}})
	if v, ok := r.snapshot(v0.version, t0); ok {
		t.Fatalf("ledger-only pieces moved the version to %d", v.version)
	}
	in := r.ledgerInput(t0)
	if !reflect.DeepEqual(in.marketView, v0) {
		t.Errorf("ledger view %+v, want the brains' %+v", in.marketView, v0)
	}
	wantGrade := []marketGrade{{customer: 1, gradePiece: gradePiece{item: ldSetLegs, most: 20000, pays: 100}}}
	wantProj := []marketWant{{owner: 2, wantPiece: wantPiece{item: ldMatB, units: 4, price: 70}}}
	if !reflect.DeepEqual(in.grade, wantGrade) || !reflect.DeepEqual(in.projects, wantProj) || !maps.Equal(in.stock, map[int32]int64{ldMatA: 7, ldMatB: 1}) {
		t.Errorf("ledger input grade %+v projects %+v stock %v", in.grade, in.projects, in.stock)
	}
	for _, bot := range []int32{1, 2, 3, 4} {
		r.leave(bot)
	}
	if in := r.ledgerInput(t0); in.grade != nil || in.projects != nil || len(in.stock) != 0 {
		t.Errorf("after leave: grade %+v projects %+v stock %v", in.grade, in.projects, in.stock)
	}
}
