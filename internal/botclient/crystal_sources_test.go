package botclient

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The D-grade gear spawned merchants sell in the crystal source tests
// (#981), at the datapack's 605 adena a Crystal D: boots and gloves of 38
// crystals, gaiters of 340, a ring dearer per crystal, and a piece cheaper
// per crystal that the setups add.
const (
	csBoots   int32 = 9301
	csGloves  int32 = 9302
	csGaiters int32 = 9303
	csRing    int32 = 9304
	csCheap   int32 = 9305
	csBootRcp int32 = 9390
	csCRcp    int32 = 9391
	csCItem   int32 = 9392
)

// crystalSourceBrain is newShotWorkshopBrain (Soulshot D and Spiritshot D
// learned, a Crystal D each) with Crystallize at level and the D-grade gear
// of the tests sold by a spawned merchant.
func crystalSourceBrain(t *testing.T, level int32, items ...Item) *Brain {
	t.Helper()
	b := newShotWorkshopBrain(t, nil, items...)
	m := b.cfg.Travel
	if m.crystals == nil {
		m.crystals = make(map[int32]crystalYield)
	}
	if m.cheapest == nil {
		m.cheapest = make(map[int32]int32)
	}
	for _, g := range []struct {
		id              int32
		count, price, p int32
	}{
		{csBoots, 38, 22990, 15000}, {csGloves, 38, 22990, 15000}, {csGaiters, 340, 205700, 137000}, {csRing, 32, 19800, 13000},
	} {
		m.crystals[g.id] = crystalYield{grade: 1, crystal: crystalD, count: g.count}
		m.cheapest[g.id], m.prices[g.id], m.spawnedSold[g.id] = g.price, g.p, true
	}
	b.world.Skills[skillCrystallize] = KnownSkill{ID: skillCrystallize, Level: level}
	b.ws.planned = false
	return b
}

// addCheapGear adds a piece a spawned merchant sells at 600 adena a Crystal
// D, cheaper per crystal than the boots, 600000 for 1000.
func addCheapGear(b *Brain) {
	m := b.cfg.Travel
	m.crystals[csCheap] = crystalYield{grade: 1, crystal: crystalD, count: 1000}
	m.cheapest[csCheap], m.prices[csCheap], m.spawnedSold[csCheap] = 600000, 400000, true
}

// keepAdena leaves the workshop tier n adena past its floor.
func keepAdena(b *Brain, n int64) {
	b.persona.Gear.KeepAdena = int32(int64(b.carried(adenaID)) - n)
}

// TestCrystalGearWants (#981): while the workshop's chains lack Crystal D
// (carried, stored, and what the gear it holds to crystallize gives), its
// shop errand's workshop tier buys the D-grade gear spawned merchants sell
// cheapest per crystal, the smallest of equal ones, as many pieces as the
// lack takes, within the adena past the tier's floor, before the shot
// crafts' ore; holding the Crystal D, or no Crystallize, buys none.
func TestCrystalGearWants(t *testing.T) {
	crystal := func(n int32) Item { return Item{ObjectID: 900, TemplateID: crystalD, Count: n} }
	tests := []struct {
		name   string
		level  int32
		items  []Item
		stored []WarehouseItem
		setup  func(b *Brain)
		want   []buyRow
	}{
		{name: "no Crystal D", level: 1, want: []buyRow{{Item: csBoots, Count: 1}}},
		{name: "one Crystal D short", level: 1, items: []Item{crystal(1)}, want: []buyRow{{Item: csBoots, Count: 1}}},
		{name: "Crystal D carried", level: 1, items: []Item{crystal(2)}},
		{name: "Crystal D stored", level: 1, stored: []WarehouseItem{{ObjectID: 700, TemplateID: crystalD, Count: 2}}},
		{name: "boots carried to crystallize", level: 1, items: []Item{{ObjectID: 950, TemplateID: csBoots, Count: 1}}},
		{name: "boots stored to crystallize", level: 1, stored: []WarehouseItem{{ObjectID: 701, TemplateID: csBoots, Count: 1}}},
		{name: "no Crystallize", level: 0},
		{name: "cheaper per crystal", level: 1, setup: addCheapGear, want: []buyRow{{Item: csCheap, Count: 1}}},
		{name: "cheaper per crystal past the budget", level: 1, setup: func(b *Brain) { addCheapGear(b); keepAdena(b, 300000) }, want: []buyRow{{Item: csBoots, Count: 1}}},
		{name: "no piece within the budget", level: 1, setup: func(b *Brain) { keepAdena(b, 19000) }},
		{name: "a customer asks for the boots", level: 1, setup: func(b *Brain) {
			b.board.demand = []marketDemand{{customer: 1, demandPiece: demandPiece{item: csBoots, most: 30000}}}
		}, want: []buyRow{{Item: csGloves, Count: 1}}},
		{name: "a large lack rounds up", level: 1, setup: func(b *Brain) { takeShotCrystals(b, 40) }, want: []buyRow{{Item: csBoots, Count: 2}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := crystalSourceBrain(t, tt.level, tt.items...)
			b.wh.private.Contents = tt.stored
			if tt.setup != nil {
				tt.setup(b)
			}
			if got := b.crystalGearWants(); !slices.Equal(got, tt.want) {
				t.Fatalf("crystalGearWants = %+v, want %+v", got, tt.want)
			}
			b.planWorkshopWants(t0)
			ws := b.wants(false)
			i := slices.IndexFunc(ws, func(w want) bool { return w.tier == tierWorkshop })
			if len(tt.want) == 0 {
				if slices.ContainsFunc(ws, func(w want) bool { return w.Item == csBoots || w.Item == csCheap || w.Item == csGloves }) {
					t.Fatalf("wants %+v, want no gear to crystallize", ws)
				}
				return
			}
			if i < 0 || ws[i].buyRow != tt.want[0] || !ws[i].ingredient {
				t.Fatalf("wants %+v, want the gear %+v first in the workshop tier, filling no slot", ws, tt.want[0])
			}
		})
	}
}

// takeShotCrystals makes the Soulshot D recipe take n Crystal D.
func takeShotCrystals(b *Brain, n int32) {
	r := b.cfg.Travel.recipes[20]
	r.Materials = []datapack.Ingredient{{ItemID: soulOre, Count: 3}, {ItemID: crystalD, Count: n}}
	b.cfg.Travel.recipes[20] = r
	b.ws.planned = false
}

// TestShopGearCrystallized (#981 AC1): a workshop with Soulshot D learned
// and no Crystal D buys one pair of boots at a spawned merchant before any
// ore, marks the piece it got bought, so the craft step crystallizes it
// even when the boots are a learned product (never a unit it had), the gear
// errand never wears it and no second piece is bought; with the Crystal D
// it yields the workshop plans the Soul Ore and buys no gear.
func TestShopGearCrystallized(t *testing.T) {
	own := Item{ObjectID: 949, TemplateID: csBoots, Count: 1, BodySlot: partFeet}
	b := crystalSourceBrain(t, 1, own)
	m := b.cfg.Travel
	m.recipes[csBootRcp] = datapack.Recipe{
		ID: csBootRcp, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: soulOre, Count: 50}}, Product: datapack.Ingredient{ItemID: csBoots, Count: 1},
	}
	m.craftItems = indexCraftItems(m.recipes)
	m.gear[csBoots] = gearItem{part: partFeet, grade: 1}
	b.world.Recipes.Dwarven = append(b.world.Recipes.Dwarven, csBootRcp)
	b.ws.planned = false
	if b.unwantedGear(own) {
		t.Fatal("own boots: unwanted, want a learned product")
	}

	b.planWorkshopWants(t0)
	if ore := b.workshopOre(); len(ore) != 0 {
		t.Fatalf("workshopOre = %+v with no Crystal D, want none", ore)
	}
	rows := b.buyRows(BuyList{Money: 1000000, ListID: 1, Items: []ShopItem{{TemplateID: csGloves, Price: 22990}, {TemplateID: csBoots, Price: 22990}}})
	if !slices.Equal(rows, []buyRow{{Item: csBoots, Count: 1}}) {
		t.Fatalf("buyRows = %+v, want one pair of boots", rows)
	}
	b.noteShopBuy(rows)
	// The server answers the RequestBuyItem with an ItemList
	// (network/merchant.go), which drains the queued InventoryUpdate.
	got := Item{ObjectID: 950, TemplateID: csBoots, Count: 1, BodySlot: partFeet}
	items := []Item{got}
	for _, it := range b.world.Inventory.Items {
		items = append(items, it)
	}
	if err := b.handle([]Event{ItemList{Items: items}}, t0); err != nil {
		t.Fatal(err)
	}
	if !b.ws.bought[got.ObjectID] || b.ws.bought[own.ObjectID] {
		t.Fatalf("bought %v, want only the piece the merchant sold, %d", b.ws.bought, got.ObjectID)
	}
	b.stampProducts(t0)
	if h := b.hold(got); !b.unwantedGear(got) || !h.Keep || !h.NoWear || b.productItem(got) {
		t.Fatalf("bought boots: unwanted %v hold %+v product %v, want kept to crystallize, never worn nor listed", b.unwantedGear(got), h, b.productItem(got))
	}
	if b.unwantedGear(own) {
		t.Fatal("own boots after the buy: unwanted, want a learned product")
	}
	if w := b.workshopCrystal().want; w[csBoots] != 1 {
		t.Fatalf("craft step crystallizes %v, want the one bought pair of boots", w)
	}
	if g := b.crystalGearWants(); len(g) != 0 {
		t.Fatalf("crystalGearWants = %+v with the boots carried, want none", g)
	}

	// The craft step crystallized the boots: 38 Crystal D.
	b.world.Apply(InventoryUpdate{Changes: []ItemChange{
		{State: ItemRemoved, Item: got},
		{State: ItemAdded, Item: Item{ObjectID: 951, TemplateID: crystalD, Count: 38}},
	}}, t0)
	b.planWorkshopWants(t0.Add(workshopBuysGap))
	if g := b.crystalGearWants(); len(g) != 0 {
		t.Fatalf("crystalGearWants = %+v holding the Crystal D, want none", g)
	}
	if ore := b.workshopOre(); !slices.ContainsFunc(ore, func(r buyRow) bool { return r.Item == soulOre }) {
		t.Fatalf("workshopOre = %+v, want the Soul Ore of the Soulshot D craft", ore)
	}
}

// Templates of the Crystal C batch tests (#982): list 1001's Crimson Sword
// dual (784 Crystal C) from two Crimson Swords (D-grade, 1758 Crystal D,
// 1063700 at a spawned merchant) and 54 Crystal D, and a dearer one per
// crystal from two other swords.
const (
	csCrimson    int32 = 127
	csCrimsonDue int32 = 2551
	csSword2     int32 = 9310
	csDual2      int32 = 9311
	csCPair            = 2 * 1063700
	// soulshotCRecipe is Recipe: Soulshot C (recipes.xml recipe 21: 15
	// Soul Ore and a Crystal C, Create Item 4); dLeatherBoots and
	// dLeatherGloves are the smallest D-grade gear merchants sell, 22,990
	// for 38 Crystal D.
	soulshotCRecipe int32 = 21
	dLeatherBoots   int32 = 40
	dLeatherGloves  int32 = 604
)

// crystalCBrain is crystalSourceBrain as a Warsmith's workshop
// (Crystallize at level) carrying five million adena and items, a learned
// target taking a Crystal C beside its Crystal D, and list 1001 of the two
// duals opened by blacksmith dualSmith.
func crystalCBrain(t *testing.T, level int32, items ...Item) *Brain {
	t.Helper()
	b := crystalSourceBrain(t, level, append([]Item{adenaStack(5000000)}, items...)...)
	m := b.cfg.Travel
	m.recipes[csCRcp] = datapack.Recipe{
		ID: csCRcp, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: soulOre, Count: 1}, {ItemID: crystalC, Count: 1}}, Product: datapack.Ingredient{ItemID: csCItem, Count: 1},
	}
	m.craftItems = indexCraftItems(m.recipes)
	b.world.Recipes.Dwarven = append(b.world.Recipes.Dwarven, csCRcp)
	m.prices[csCItem], m.prices[crystalC] = 5000, 3000
	m.gear[csCItem] = gearItem{part: partHead, grade: 2}
	m.gear[csCrimson] = gearItem{part: partRHand, kind: "SWORD", grade: 1}
	m.gear[csSword2] = gearItem{part: partRHand, kind: "SWORD", grade: 1}
	m.gear[csCrimsonDue] = gearItem{part: partLRHand, kind: kindDual, grade: 2}
	m.gear[csDual2] = gearItem{part: partLRHand, kind: kindDual, grade: 2}
	m.crystals[csCrimson] = crystalYield{grade: 1, crystal: crystalD, count: 1758}
	m.crystals[csSword2] = crystalYield{grade: 1, crystal: crystalD, count: 2000}
	m.crystals[csCrimsonDue] = crystalYield{grade: 2, crystal: crystalC, count: 784}
	m.crystals[csDual2] = crystalYield{grade: 2, crystal: crystalC, count: 1148}
	m.prices[csCrimson], m.prices[csSword2], m.prices[csCrimsonDue], m.prices[csDual2] = 967000, 1100000, 1960000, 2900000
	m.cheapest[csCrimson], m.cheapest[csSword2] = 1063700, 1600000
	m.spawnedSold[csCrimson], m.spawnedSold[csSword2] = true, true
	row := func(product, weapon int32, crystals int) datapack.MultisellRow {
		return datapack.MultisellRow{
			Ingredients: []datapack.MultisellItem{{ItemID: weapon, Count: 1}, {ItemID: weapon, Count: 1}, {ItemID: crystalD, Count: crystals}, {ItemID: adenaID, Count: 94250, TaxIngredient: true}},
			Products:    []datapack.MultisellItem{{ItemID: product, Count: 1}},
		}
	}
	list := &multisellList{
		name: dualList, id: dualListID, rows: []datapack.MultisellRow{row(csCrimsonDue, csCrimson, 54), row(csDual2, csSword2, 178)},
		reach: []multisellReach{{npc: dualSmith, bypasses: []string{"Link common/duals_01.htm", "multisell 1001"}}},
	}
	m.multisells = map[int32][]multisellSource{csCrimsonDue: {{list: list, entry: 0}}, csDual2: {{list: list, entry: 1}}}
	m.dualGear = indexExchangeGear(m.multisells, m.gear, dualList)
	m.spawns[dualSmith] = []Point{{X: 3000}}
	b.ws.planned = false
	return b
}

// TestCrystalCBatch (#982): a Warsmith's workshop short of Crystal C plans
// list 1001's dual cheapest per Crystal C, buys its two swords in the gear
// tier and the Crystal D it takes through the D-grade gear (crystalGearWants),
// keeps them from the craft step and the gear errand, trades them in once
// carried, and crystallizes the dual it gets; Crystal C held, an Artisan,
// or the adena past the floor short of the swords plan none.
func TestCrystalCBatch(t *testing.T) {
	crimson := func(obj int32) Item {
		return Item{ObjectID: obj, TemplateID: csCrimson, Count: 1, BodySlot: partRHand}
	}
	dual := Item{ObjectID: 960, TemplateID: csCrimsonDue, Count: 1, BodySlot: partLRHand}
	tests := []struct {
		name  string
		level int32
		items []Item
		setup func(b *Brain)
		// offer is the planned batch's dual, 0 for none; swords the
		// swords the gear tier buys, gear the D-grade gear to crystallize.
		offer  int32
		swords int32
		gear   []buyRow
		ready  bool
	}{
		{name: "short of Crystal C", level: 2, offer: csCrimsonDue, swords: 2, gear: []buyRow{{Item: csBoots, Count: 2}}},
		{name: "Crystal C carried", level: 2, items: []Item{{ObjectID: 961, TemplateID: crystalC, Count: 1}}, gear: []buyRow{{Item: csBoots, Count: 1}}},
		{name: "Artisan", level: 1, gear: []buyRow{{Item: csBoots, Count: 1}}},
		{name: "swords past the budget", level: 2, setup: func(b *Brain) { keepAdena(b, csCPair-1) }, gear: []buyRow{{Item: csBoots, Count: 1}}},
		{name: "one sword carried", level: 2, items: []Item{crimson(962)}, setup: func(b *Brain) { keepAdena(b, csCPair/2) }, offer: csCrimsonDue, swords: 1, gear: []buyRow{{Item: csBoots, Count: 2}}},
		{name: "swords and Crystal D carried", level: 2, items: []Item{crimson(962), crimson(963), {ObjectID: 964, TemplateID: crystalD, Count: 56}}, offer: csCrimsonDue, ready: true},
		{name: "dual carried", level: 2, items: []Item{dual}, gear: []buyRow{{Item: csBoots, Count: 1}}},
		{name: "row refused", level: 2, setup: func(b *Brain) {
			b.exchange.refused = map[multisellSource]bool{b.cfg.Travel.multisells[csCrimsonDue][0]: true}
		}, offer: csDual2, swords: 2, gear: []buyRow{{Item: csBoots, Count: 5}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := crystalCBrain(t, tt.level, tt.items...)
			if tt.setup != nil {
				tt.setup(b)
			}
			o, ok := b.plannedExchange()
			if got := map[bool]int32{true: o.item}[ok]; got != tt.offer || ok && !o.batch {
				t.Fatalf("planned exchange %d (batch %v), want %d", got, o.batch, tt.offer)
			}
			var swords int32
			for _, r := range b.exchangeWants() {
				if r.Item == o.gear[0] {
					swords += r.Count
				}
			}
			if swords != tt.swords {
				t.Fatalf("exchangeWants buy %d swords, want %d", swords, tt.swords)
			}
			if tt.swords > 0 {
				// The merchant's rows: a row a sword (non-stackable).
				shop := BuyList{Money: b.carried(adenaID), ListID: 1, Items: []ShopItem{{TemplateID: o.gear[0], Price: b.cfg.Travel.cheapest[o.gear[0]]}}}
				var rows []buyRow
				for _, r := range b.buyRows(shop) {
					if r.Item == o.gear[0] {
						rows = append(rows, r)
					}
				}
				if len(rows) != int(tt.swords) || slices.ContainsFunc(rows, func(r buyRow) bool { return r.Count != 1 }) {
					t.Fatalf("buyRows swords %+v, want %d rows of one", rows, tt.swords)
				}
			}
			if got := b.crystalGearWants(); !slices.Equal(got, tt.gear) {
				t.Fatalf("crystalGearWants = %+v, want %+v", got, tt.gear)
			}
			if _, ok := b.exchangeReady(); ok != tt.ready {
				t.Fatalf("exchangeReady = %v, want %v", ok, tt.ready)
			}
			for _, it := range b.world.Inventory.Items {
				switch it.TemplateID {
				case csCrimson:
					if h := b.hold(it); b.unwantedGear(it) || !b.inKeepSet(it.TemplateID) || !h.NoWear {
						t.Errorf("sword: unwanted %v hold %+v, want kept for the exchange, never worn", b.unwantedGear(it), h)
					}
				case csCrimsonDue:
					if !b.unwantedGear(it) || b.workshopCrystal().want[csCrimsonDue] != 1 {
						t.Errorf("dual: unwanted %v, want crystallized at the craft step", b.unwantedGear(it))
					}
				}
			}
		})
	}
}

// TestCrystalExchangeDatapack (#982): on the datapack, a Warsmith's
// workshop with Soulshot C learned and no Crystal C plans list 1001's
// Crimson Sword × Crimson Sword, the cheapest per Crystal C with the
// Crystal D it takes at the merchants' D gear's 605 a crystal (Saber ×
// Sword of Revolution's pair is cheaper per crystal, but takes 362 Crystal
// D), and Leather Boots or Crafted Leather Gloves as the D gear.
func TestCrystalExchangeDatapack(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := datapack.Load(dir)
	if err != nil {
		t.Fatalf("Load(%s): %v", dir, err)
	}
	b := newWorkshopBrain(t, time.Hour, time.Hour, adenaStack(5000000))
	b.cfg.Travel = NewTravelMap(dp, DefaultSupplyConfig())
	b.world.Recipes = RecipeBook{Dwarven: []int32{soulshotCRecipe}, DwarvenKnown: true, CommonKnown: true}
	b.world.Skills[skillCreateItem] = KnownSkill{ID: skillCreateItem, Level: 4}
	b.world.Skills[skillCrystallize] = KnownSkill{ID: skillCrystallize, Level: 2}
	b.wh.private = WarehouseStatus{Known: true}
	b.ws.planned = false
	o, ok := b.plannedExchange()
	if !ok || o.item != csCrimsonDue || !slices.Equal(o.gear, []int32{csCrimson, csCrimson}) || o.crystals != [2]int64{54, 0} || o.spend != 2*1063700 {
		t.Fatalf("planned exchange %+v (ok %v), want the Crimson Sword dual for two Crimson Swords and 54 Crystal D", o, ok)
	}
	if p, c := b.crystalDCost(); p*38 != c*22990 {
		t.Fatalf("crystalDCost = %d for %d, want 605 a crystal", p, c)
	}
	if g := b.crystalGearWants(); len(g) != 1 || g[0].Count != 2 || g[0].Item != dLeatherBoots && g[0].Item != dLeatherGloves {
		t.Fatalf("crystalGearWants = %+v, want two 38-crystal pieces for the 54 Crystal D", g)
	}
}

// TestBuyRowsPiecesOneARow (#981, #982): the server refuses a buy row of
// more than one of a non-stackable item (merchant.Service.Buy,
// BuyQuantityExceeded), so the shop errand buys the gear to crystallize
// and the batch's swords a row a piece, never a row of two.
func TestBuyRowsPiecesOneARow(t *testing.T) {
	tests := []struct {
		name  string
		setup func(b *Brain)
		items []ShopItem
		item  int32
		want  int
	}{
		{
			name: "two pairs of boots to crystallize", setup: func(b *Brain) { takeShotCrystals(b, 40) },
			items: []ShopItem{{TemplateID: csBoots, Price: 22990}}, item: csBoots, want: 2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := crystalSourceBrain(t, 1)
			tt.setup(b)
			b.planWorkshopWants(t0)
			rows := b.buyRows(BuyList{Money: 1000000, ListID: 1, Items: tt.items})
			n := 0
			for _, r := range rows {
				if b.piece(r.Item) && r.Count != 1 {
					t.Fatalf("buyRows = %+v, want a row a piece", rows)
				}
				if r.Item == tt.item {
					n++
				}
			}
			if n != tt.want {
				t.Fatalf("buyRows = %+v, want %d rows of %d", rows, tt.want, tt.item)
			}
		})
	}
}
