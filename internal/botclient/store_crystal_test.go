package botclient

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// pdCrystalsD is the Crystal D stack of the products fixture's crystal
// tests: fifty units, no target takes any.
var pdCrystalsD = Item{ObjectID: 9607, TemplateID: crystalD, Count: 50}

// newCrystalProductBrain is newProductBrain carrying 1000 adena and the
// two sold crystals only, Crystal D at its datapack reference price (650).
func newCrystalProductBrain(t *testing.T) *Brain {
	t.Helper()
	b := newProductBrain(t, adenaStack(1000), pdCrystals, pdCrystalsD)
	b.cfg.Travel.prices[crystalD] = 650
	return b
}

// takeCrystals makes the sword's recipe (a learned target) take n units of
// each crystal beside its ore, so the keep hook counts them.
func takeCrystals(b *Brain, n map[int32]int32) {
	r := b.cfg.Travel.recipes[wsSwordRcp]
	r.Materials = []datapack.Ingredient{{ItemID: wsOre, Count: 2}}
	for _, t := range []int32{crystalD, crystalC} {
		if n[t] > 0 {
			r.Materials = append(r.Materials, datapack.Ingredient{ItemID: t, Count: n[t]})
		}
	}
	b.cfg.Travel.recipes[wsSwordRcp] = r
	b.ws.planned = false
}

// TestWorkshopCrystallizesAndListsCrystalD (#892, CM10): an Artisan's
// workshop crystallizes its unwanted D-grade weapon, one
// RequestCrystallizeItem, keeps the Crystal D it yields from the
// merchant's sale, and lists every unit no target takes in its sell store
// at the session's markup of the reference price.
func TestWorkshopCrystallizesAndListsCrystalD(t *testing.T) {
	spare := Item{ObjectID: 301, TemplateID: czWeapon, Count: 1}
	b := crystalBrain(t, 1, adenaStack(1000), spare)
	p := &b.persona.Workshop
	p.ProductMarkupMin, p.ProductMarkupMax, p.Budget = 100, 100, 5000000

	now := at(time.Minute)
	b.ws.step, b.ws.deadline = wsCraft, now.Add(workshopStepTimeout)
	a, held := craftStep(t, b, now)
	if !held || a.kind != actCrystallize || a.object != spare.ObjectID {
		t.Fatalf("craft step: %d object %d held %v, want the D-grade weapon crystallized", a.kind, a.object, held)
	}
	if a, held := b.ruleWorkshop(now.Add(50 * time.Millisecond)); !held || a.kind != actHold {
		t.Fatalf("before the answer: %d held %v, want a hold: one RequestCrystallizeItem per answer", a.kind, held)
	}
	crystals := Item{ObjectID: 600, TemplateID: crystalD, Count: 1170}
	if err := b.handle([]Event{
		SystemMessage{ID: msgItemCrystallized},
		InventoryUpdate{Changes: []ItemChange{{State: ItemRemoved, Item: spare}, {State: ItemAdded, Item: crystals}}},
	}, now.Add(100*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if a, held := b.ruleWorkshop(now.Add(craftGap + craftJitter)); held || a.kind != actHold || b.ws.step != wsSessions {
		t.Fatalf("crystallized: %d held %v step %d, want the step's end", a.kind, held, b.ws.step)
	}

	if !b.hold(crystals).Keep {
		t.Error("keep hook releases Crystal D, want it kept for the sell store")
	}
	if _, ok := b.junk()[crystals.ObjectID]; ok {
		t.Error("Crystal D is junk, want it kept for the sell store")
	}
	if n := b.spareCrystals(crystalD); n != int64(crystals.Count) {
		t.Errorf("spare Crystal D %d, want all %d", n, crystals.Count)
	}
	if !b.productWork() {
		t.Error("productWork = false, want the sell kind to have Crystal D to sell")
	}
	b.store.candidates = []StoreItem{pdCand(adenaStack(1000)), pdCand(crystals)}
	want := []storeRow{{Object: crystals.ObjectID, Count: crystals.Count, Price: 650}}
	if got := b.productRows(); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows %+v, want the Crystal D %+v", got, want)
	}
}

// TestProductRowsCrystals: each sold crystal is cut to its own spare units
// (spareCrystals): what the learned targets' chains take of it, less what
// the private warehouse holds of it.
func TestProductRowsCrystals(t *testing.T) {
	c := storeRow{Object: pdCrystals.ObjectID, Count: 10, Price: 3000}
	d := func(n int32) storeRow { return storeRow{Object: pdCrystalsD.ObjectID, Count: n, Price: 650} }
	tests := []struct {
		name  string
		setup func(b *Brain)
		want  []storeRow
		work  bool
	}{
		{name: "both crystals by value", want: []storeRow{c, d(50)}, work: true},
		{name: "the targets take twenty Crystal D", setup: func(b *Brain) {
			takeCrystals(b, map[int32]int32{crystalD: 20})
		}, want: []storeRow{c, d(30)}, work: true},
		{name: "the warehouse holds fifteen of the twenty", setup: func(b *Brain) {
			takeCrystals(b, map[int32]int32{crystalD: 20})
			b.wh.private = WarehouseStatus{Known: true, Contents: []WarehouseItem{{TemplateID: crystalD, Count: 15}, {TemplateID: crystalC, Count: 4}}}
		}, want: []storeRow{c, d(45)}, work: true},
		{name: "Crystal C taken leaves Crystal D whole", setup: func(b *Brain) {
			takeCrystals(b, map[int32]int32{crystalC: 10})
		}, want: []storeRow{d(50)}, work: true},
		{name: "the targets take every crystal", setup: func(b *Brain) {
			takeCrystals(b, map[int32]int32{crystalD: 50, crystalC: 10})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newCrystalProductBrain(t)
			if tt.setup != nil {
				tt.setup(b)
			}
			if got := b.productWork(); got != tt.work {
				t.Errorf("productWork = %v, want %v", got, tt.work)
			}
			b.store.candidates = []StoreItem{pdCand(pdCrystalsD), pdCand(pdCrystals)}
			if got := b.productRows(); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("rows %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestCrystalDListingOnBoard (#892): the workshop's sell session lists its
// Crystal D, and a buyer bot reading the market board sees the listing.
func TestCrystalDListingOnBoard(t *testing.T) {
	rows := []storeRow{{Object: pdCrystals.ObjectID, Count: 10, Price: 3000}, {Object: pdCrystalsD.ObjectID, Count: 50, Price: 650}}
	manage := PrivateStoreManageListSell{OwnerID: selfID, Adena: 1000, Candidates: []StoreItem{pdCand(pdCrystalsD), pdCand(pdCrystals)}}
	b := newCrystalProductBrain(t)
	b.world.Skills[skillCreateItem] = KnownSkill{ID: skillCreateItem, Level: 3}
	runTrainerSteps(t, b, []trainerStep{
		{name: "the town spell picks the sell store", at: time.Second},
		{name: "open", at: 2 * time.Second, wantRule: "store", wantKind: actStoreManage, wantPayload: botwire.EncodeRequestPrivateStoreManageSell()},
		{name: "wait for the manage list", at: 2*time.Second + 500*time.Millisecond, wantRule: "store"},
		{name: "title", at: 3 * time.Second, events: []Event{manage}, wantRule: "store", wantKind: actStoreTitle, wantPayload: botwire.EncodeSetPrivateStoreMsgSell("Workshop")},
		{name: "list", at: 4 * time.Second, wantRule: "store", wantKind: actStoreList, wantPayload: botwire.EncodeSetPrivateStoreListSell(false, rows)},
		{name: "wait for the store", at: 5 * time.Second, wantRule: "store"},
		{
			name: "open for business", at: 6 * time.Second,
			setup:    func(b *Brain) { b.world.Self.StoreType = storeTypeSell },
			events:   []Event{ChangeWaitType{ObjectID: selfID, Type: WaitSitting}},
			wantRule: "store",
		},
	})
	buyer := newStoreBrain(t, 0, adenaStack(100000))
	buyer.cfg.Market = b.cfg.Stores
	v := buyer.readBoard(at(7 * time.Second))
	want := []marketSellRow{{item: crystalC, count: 10, price: 3000}, {item: crystalD, count: 50, price: 650}}
	// Every workshop listing names its Create Item level (a scroll sale
	// reads it, #903).
	if len(v.listings) != 1 || v.listings[0].kind != storeSell || v.listings[0].owner != selfID || !reflect.DeepEqual(v.listings[0].sell, want) || v.listings[0].createItem != 3 {
		t.Fatalf("buyer's board listings %+v, want the workshop's crystal rows %+v at Create Item 3", v.listings, want)
	}
}
