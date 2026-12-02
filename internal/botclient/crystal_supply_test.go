package botclient

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// learnCzWeapon makes the D weapon of the crystallize tests a learned
// target's product: a dwarven recipe of ore in the book.
func learnCzWeapon(b *Brain) {
	m := b.cfg.Travel
	m.recipes[wcCzRcp] = datapack.Recipe{
		ID: wcCzRcp, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: czWeapon, Count: 1},
	}
	m.craftItems = indexCraftItems(m.recipes)
	m.gear[czWeapon] = gearItem{}
	b.world.Recipes.Dwarven = append(b.world.Recipes.Dwarven, wcCzRcp)
	b.ws.planned = false
}

// TestWorkshopProductAge (#948): a D-grade gear product the workshop
// crafted stays a product, kept and listed, until ProductAge after the
// first stamp that saw it; then the keep hook keeps it to crystallize, the
// sell store no longer lists it and the craft step crystallizes it, never
// a fresh unit of its template. A customer asking for it keeps it a
// product; ProductAge 0 ages none.
func TestWorkshopProductAge(t *testing.T) {
	old := Item{ObjectID: 301, TemplateID: czWeapon, Count: 1}
	fresh := Item{ObjectID: 302, TemplateID: czWeapon, Count: 1}
	const age = 2 * time.Hour
	start := at(time.Minute)
	for _, tt := range []struct {
		name   string
		age    time.Duration
		after  time.Duration
		asked  bool
		wantOK bool
	}{
		{"before the age", age, age - time.Second, false, false},
		{"at the age", age, age, false, true},
		{"asked for on the board", age, age, true, false},
		{"age 0", 0, 10 * age, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := crystalBrain(t, 1, adenaStack(1000), old)
			learnCzWeapon(b)
			b.persona.Gear.Equip = false
			b.persona.Workshop.ProductAge = tt.age
			b.persona.Workshop.ProductMarkupMin, b.persona.Workshop.ProductMarkupMax, b.persona.Workshop.Budget = 100, 100, 5000000
			if tt.asked {
				b.board.demand = []marketDemand{{demandPiece: demandPiece{item: czWeapon, most: 1}}}
			}
			b.stampProducts(start)
			if b.unwantedGear(old) || !b.productItem(old) {
				t.Fatalf("fresh: unwanted %v product %v, want a product to sell", b.unwantedGear(old), b.productItem(old))
			}
			b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: fresh}}}, start)
			now := start.Add(tt.after)
			b.ws.step, b.ws.deadline, b.ws.until = wsCraft, now.Add(workshopStepTimeout), now.Add(time.Hour)
			a, _ := craftStep(t, b, now)
			crystallized := a.kind == actCrystallize
			if crystallized && a.object != old.ObjectID {
				t.Fatalf("crystallized object %d, want only the old product %d", a.object, old.ObjectID)
			}
			if crystallized != tt.wantOK || b.unwantedGear(old) != tt.wantOK || b.productItem(old) == tt.wantOK {
				t.Fatalf("old product: crystallized %v unwanted %v listed %v, want crystallized %v", crystallized, b.unwantedGear(old), b.productItem(old), tt.wantOK)
			}
			if !b.hold(old).Keep {
				t.Error("old product not kept, want it kept for the store or the craft step")
			}
			if b.unwantedGear(fresh) || !b.productItem(fresh) {
				t.Errorf("fresh unit: unwanted %v product %v, want it a product", b.unwantedGear(fresh), b.productItem(fresh))
			}
		})
	}
}

// TestProductRowsAskedShot (#948): a shot customers ask for on the board
// takes one of the sell list's rows ahead of the price ranking, which
// leaves it unlisted otherwise.
func TestProductRowsAskedShot(t *testing.T) {
	shots := Item{ObjectID: 9608, TemplateID: soulshotD, Count: 156}
	for _, tt := range []struct {
		name  string
		asked bool
		first int32
	}{
		{"no customer asks", false, pdSword.ObjectID},
		{"customers ask for Soulshot D", true, shots.ObjectID},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := newProductBrain(t, adenaStack(1000), pdSword, pdHelm, pdSwordScroll, pdCrystals, shots)
			m := b.cfg.Travel
			maps.Copy(m.recipes, map[int32]datapack.Recipe{20: shotRecipes[20]})
			m.craftItems = indexCraftItems(m.recipes)
			m.prices[soulshotD] = 10
			b.world.Recipes.Dwarven = append(b.world.Recipes.Dwarven, 20)
			b.world.Skills[skillCreateItem] = KnownSkill{ID: skillCreateItem, Level: 2}
			b.world.Self.StorageLimits.SellStore = 3
			b.ws.planned = false
			if !b.productItem(shots) {
				t.Fatal("Soulshot D is no product, want the learned shot sold")
			}
			if tt.asked {
				b.board.demand = []marketDemand{{customer: 5001, demandPiece: demandPiece{item: soulshotD, most: 15, recipe: 20}}}
			}
			b.store.candidates = []StoreItem{pdCand(pdHelm), pdCand(shots), pdCand(pdCrystals), pdCand(pdSwordScroll), pdCand(pdSword)}
			rows := b.productRows()
			if len(rows) != 3 || rows[0].Object != tt.first {
				t.Fatalf("rows %+v, want 3 rows led by object %d", rows, tt.first)
			}
			listed := false
			for _, r := range rows {
				listed = listed || r.Object == shots.ObjectID
			}
			if listed != tt.asked {
				t.Errorf("shot listed %v, want %v", listed, tt.asked)
			}
		})
	}
}

// gearBuyBrain is newBuyBrain carrying a million adena, the ore, the gem
// and worn the crystallize tests' D weapon (1170 Crystal D at 650 for
// 644000 adena), Crystallize 1, and the sword's chain taking one Crystal D
// beside its ore, so the workshop is short of Crystal D.
func gearBuyBrain(t *testing.T, items ...Item) *Brain {
	t.Helper()
	b := newBuyBrain(t, append([]Item{adenaStack(1000000), buyOre, buyGem, {ObjectID: 9510, TemplateID: czWeapon, Count: 1, Equipped: true}}, items...)...)
	cz, m := czMap(), b.cfg.Travel
	m.crystals = cz.crystals
	maps.Copy(m.prices, cz.prices)
	b.world.Skills[skillCrystallize] = KnownSkill{ID: skillCrystallize, Level: 1}
	takeCrystals(b, map[int32]int32{crystalD: 1})
	b.store.buy.markup = 70
	b.store.buy.candidates = append(append([]botwire.BuyStoreItem(nil), buyManage.Candidates...),
		botwire.BuyStoreItem{TemplateID: czWeapon, Count: 1, ReferencePrice: 644000})
	return b
}

// TestBuyGearRows (#948): while its chains lack Crystal D, the buy store
// lists one unit of the D-grade gear it holds, worn included, after the
// materials, at the markup (over the merchant's buy-back, under its
// crystals' worth); a piece a fighter sells it is marked bought, kept to
// crystallize, and the session ends once no row still buys. Holding the
// Crystal D, or gear worth less as crystals, lists none.
func TestBuyGearRows(t *testing.T) {
	gearRow := botwire.BuyListRow{TemplateID: czWeapon, Count: 1, Price: 450800}
	t.Run("short of Crystal D", func(t *testing.T) {
		b := gearBuyBrain(t)
		rows := b.buyListRows()
		if len(rows) != 3 || rows[2] != gearRow {
			t.Fatalf("rows %+v, want the gem, the ore and the gear row %+v", rows, gearRow)
		}
		b.store.kind, b.store.step, b.world.Self.StoreType = storeBuy, storeOpen, 3
		sold := Item{ObjectID: 9600, TemplateID: czWeapon, Count: 1}
		b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: sold}}}, t0)
		b.buyInventory()
		if !b.ws.bought[sold.ObjectID] || !b.unwantedGear(sold) || !b.hold(sold).Keep {
			t.Fatalf("sold piece: bought %v unwanted %v, want it kept to crystallize", b.ws.bought[sold.ObjectID], b.unwantedGear(sold))
		}
		if b.store.step != storeOpen {
			t.Errorf("step %d, want the session open while materials lack", b.store.step)
		}
	})
	t.Run("gear only: work, and the end once bought", func(t *testing.T) {
		b := gearBuyBrain(t)
		b.world.Apply(InventoryUpdate{Changes: []ItemChange{
			{State: ItemRemoved, Item: buyOre}, {State: ItemRemoved, Item: buyGem},
		}}, t0)
		if !b.buyWork() {
			t.Fatal("buyWork = false, want gear to buy")
		}
		b.store.buy.candidates = []botwire.BuyStoreItem{{TemplateID: czWeapon, Count: 1, ReferencePrice: 644000}}
		if rows := b.buyListRows(); len(rows) != 1 || rows[0] != gearRow {
			t.Fatalf("rows %+v, want the gear row only", rows)
		}
		b.store.kind, b.store.step, b.world.Self.StoreType = storeBuy, storeOpen, 3
		b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: Item{ObjectID: 9600, TemplateID: czWeapon, Count: 1}}}}, t0)
		b.buyInventory()
		if b.store.step != storeQuit {
			t.Errorf("step %d, want the quit once the gear row is filled", b.store.step)
		}
	})
	for _, tt := range []struct {
		name  string
		setup func(b *Brain)
	}{
		{"holding Crystal D", func(b *Brain) {
			b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: Item{ObjectID: 9700, TemplateID: crystalD, Count: 1}}}}, t0)
		}},
		{"worth less as crystals", func(b *Brain) { b.cfg.Travel.prices[crystalD] = 100 }},
		{"a customer asks for it", func(b *Brain) {
			b.board.demand = []marketDemand{{demandPiece: demandPiece{item: czWeapon, most: 1}}}
		}},
		{"only enchanted", func(b *Brain) {
			it := b.world.Inventory.Items[9510]
			it.Enchant = 3
			b.world.Inventory.Items[9510] = it
			c := &b.store.buy.candidates[len(b.store.buy.candidates)-1]
			c.Enchant = 3
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := gearBuyBrain(t)
			tt.setup(b)
			for _, r := range b.buyListRows() {
				if r.TemplateID == czWeapon {
					t.Fatalf("rows list the gear %+v, want none", r)
				}
			}
			if b.gearWork(b.buyBudget()) {
				t.Error("gearWork = true, want no gear to buy")
			}
		})
	}
}

// TestBoughtProductCrystallized (#948): a piece a fighter sells the buy store
// whose template is a learned target's product is marked bought and kept to
// crystallize, never listed; the craft step crystallizes it, not the
// workshop's own unit of the template, which stays a listed product.
func TestBoughtProductCrystallized(t *testing.T) {
	own := Item{ObjectID: 9601, TemplateID: czWeapon, Count: 1}
	sold := Item{ObjectID: 9600, TemplateID: czWeapon, Count: 1}
	b := gearBuyBrain(t, own)
	learnCzWeapon(b)
	b.stampProducts(t0)
	if rows := b.buyListRows(); !slices.ContainsFunc(rows, func(r botwire.BuyListRow) bool { return r.TemplateID == czWeapon }) {
		t.Fatalf("rows %+v, want a gear row for the product template", rows)
	}
	b.store.kind, b.store.step, b.world.Self.StoreType = storeBuy, storeOpen, 3
	b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: sold}}}, t0)
	b.buyInventory()
	if !b.ws.bought[sold.ObjectID] || b.ws.bought[own.ObjectID] {
		t.Fatalf("bought %v, want only the sold piece %d", b.ws.bought, sold.ObjectID)
	}

	// The craft step's brain: the bought marks as the buy store left them.
	c := crystalBrain(t, 1, adenaStack(1000), own, sold)
	learnCzWeapon(c)
	c.persona.Gear.Equip = false
	c.persona.Workshop.ProductMarkupMin, c.persona.Workshop.ProductMarkupMax, c.persona.Workshop.Budget = 100, 100, 5000000
	c.ws.bought = maps.Clone(b.ws.bought)
	c.stampProducts(t0)
	if !c.unwantedGear(sold) || c.productItem(sold) || !c.hold(sold).Keep {
		t.Errorf("sold piece: unwanted %v product %v, want it kept to crystallize, not listed", c.unwantedGear(sold), c.productItem(sold))
	}
	if c.unwantedGear(own) || !c.productItem(own) {
		t.Errorf("own unit: unwanted %v product %v, want it a listed product", c.unwantedGear(own), c.productItem(own))
	}
	now := at(time.Minute)
	c.ws.step, c.ws.deadline, c.ws.until = wsCraft, now.Add(workshopStepTimeout), now.Add(time.Hour)
	if a, _ := craftStep(t, c, now); a.kind != actCrystallize || a.object != sold.ObjectID {
		t.Fatalf("craft step: action %d object %d, want the crystallize of the bought piece %d", a.kind, a.object, sold.ObjectID)
	}
	if c.unwantedGear(own) || !c.productItem(own) {
		t.Errorf("own unit after the craft step: unwanted %v product %v, want it a listed product", c.unwantedGear(own), c.productItem(own))
	}
}
