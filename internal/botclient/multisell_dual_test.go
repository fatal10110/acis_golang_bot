package botclient

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Templates and objects of the dual-sword tests: a D dual list 1001 makes
// from two Artisan's Swords (gearShop's, 644000 each) and 145 Crystal D,
// and a C dual it makes from the C sword no merchant sells.
const (
	dualSword    int32 = 2516
	dualSwordC   int32 = 2561
	dualSmith    int32 = 30526
	dualObj            = int32(0x20000060)
	dualCrystals       = 145
	dualPair           = 2 * 644000
	dualLevel          = 30
)

var dualTemplates = map[int32]datapack.Item{
	dualSword:  {ID: dualSword, Type: "Weapon", BodyPart: "lrhand", Kind: "DUAL", Grade: 1, Price: 1000000, Stats: datapack.Stats{PAtk: 100, MAtk: 60, PAtkSpd: 325}},
	dualSwordC: {ID: dualSwordC, Type: "Weapon", BodyPart: "lrhand", Kind: "DUAL", Grade: 2, Price: 2000000, Stats: datapack.Stats{PAtk: 150, MAtk: 80, PAtkSpd: 325}},
	cSword:     shadowTemplates[cSword],
}

var dualListID = botwire.MultiSellListID(dualList)

// dualRows are list 1001's rows of the tests: the D dual from two
// Artisan's Swords, the C dual from two C swords, the adena a tax
// ingredient of the untaxed list.
func dualRows() []datapack.MultisellRow {
	row := func(product, weapon int32, crystals int) datapack.MultisellRow {
		return datapack.MultisellRow{
			Ingredients: []datapack.MultisellItem{{ItemID: weapon, Count: 1}, {ItemID: weapon, Count: 1}, {ItemID: crystalD, Count: crystals}, {ItemID: adenaID, Count: 94250, TaxIngredient: true}},
			Products:    []datapack.MultisellItem{{ItemID: product, Count: 1}},
		}
	}
	return []datapack.MultisellRow{row(dualSword, artisansSword, dualCrystals), row(dualSwordC, cSword, 285)}
}

// newDualBrain is a level 30 Gladiator with Expertise D carrying items at
// the origin, on newGearBrain's travel map (merchant 30001 spawned, its
// gearShop selling the Artisan's Sword) with the dual templates and list
// 1001, opened by blacksmith 30526 spawned at (3000, 0) through
// duals_01.htm.
func newDualBrain(t *testing.T, items ...Item) *Brain {
	t.Helper()
	b := newGearBrain(t, 1, items...)
	b.persona.Gear.Classes = defaultGearClasses()
	b.world.Self.ClassID, b.world.Self.Level = 2, dualLevel
	m := b.cfg.Travel
	all := make(map[int32]datapack.Item, len(gearTemplates)+len(dualTemplates))
	for _, src := range []map[int32]datapack.Item{gearTemplates, dualTemplates} {
		for id, it := range src {
			all[id] = it
		}
	}
	m.gear, m.shopGear = indexGear(all, m.cheapest)
	m.spawnedSold = spawnedSold(m.shops, m.spawns)
	list := &multisellList{
		name: dualList, id: dualListID, rows: dualRows(),
		reach: []multisellReach{{npc: dualSmith, bypasses: []string{"Link common/duals_01.htm", "multisell 1001"}}},
	}
	m.multisells = map[int32][]multisellSource{dualSword: {{list: list, entry: 0}}, dualSwordC: {{list: list, entry: 1}}}
	m.dualGear = indexExchangeGear(m.multisells, m.gear, dualList)
	m.spawns[dualSmith] = []Point{{X: 3000}}
	return b
}

// Carried ingredients of the dual tests.
func dualCrystalStack(n int32) Item { return Item{ObjectID: 600, TemplateID: crystalD, Count: n} }

var (
	dualArtisan1 = Item{ObjectID: 610, TemplateID: artisansSword, Count: 1, BodySlot: partRHand}
	dualArtisan2 = Item{ObjectID: 611, TemplateID: artisansSword, Count: 1, BodySlot: partRHand}
	dualC1       = Item{ObjectID: 612, TemplateID: cSword, Count: 1, BodySlot: partRHand}
	dualC2       = Item{ObjectID: 613, TemplateID: cSword, Count: 1, BodySlot: partRHand}
)

func TestIndexDualGear(t *testing.T) {
	b := newDualBrain(t)
	if got := b.cfg.Travel.dualGear; !slices.Equal(got, []int32{dualSword, dualSwordC}) {
		t.Fatalf("dualGear = %v, want both duals", got)
	}
	// A shadow list's row is no dual recipe.
	shadow := &multisellList{name: "319463001", rows: []datapack.MultisellRow{shadowRow(dualSword)}}
	if got := indexExchangeGear(map[int32][]multisellSource{dualSword: {{list: shadow}}}, b.cfg.Travel.gear, dualList); len(got) != 0 {
		t.Fatalf("dualGear = %v from a shadow list", got)
	}
}

// TestDualPlan checks when the gear plan holds list 1001's dual (owner
// question 4): a class wielding duals with the Crystal D carried or listed
// in a store, the missing weapons sold by a spawned merchant; at the adena
// the row still takes and the carried crystals' opportunity cost (MS5).
func TestDualPlan(t *testing.T) {
	tests := []struct {
		name  string
		items []Item
		setup func(b *Brain)
		want  int32
		price int64
	}{
		{name: "crystals carried", items: []Item{adenaStack(2000000), dualCrystalStack(dualCrystals)}, want: dualSword, price: dualPair},
		{name: "crystals listed", items: []Item{adenaStack(2000000)}, setup: func(b *Brain) { b.listings.prices = map[int32]int64{crystalD: 99} }, want: dualSword, price: dualPair + dualCrystals*99},
		{name: "some crystals carried, the rest listed", items: []Item{adenaStack(2000000), dualCrystalStack(100)}, setup: func(b *Brain) { b.listings.prices = map[int32]int64{crystalD: 99} }, want: dualSword, price: dualPair + dualCrystals*99},
		{name: "crystals carried at their opportunity cost", items: []Item{adenaStack(2000000), dualCrystalStack(dualCrystals)}, setup: func(b *Brain) { b.cfg.Travel.prices = map[int32]int32{crystalD: 650} }, want: dualSword, price: dualPair + dualCrystals*325},
		{name: "too few crystals, none listed", items: []Item{adenaStack(2000000), dualCrystalStack(100)}},
		{name: "no crystals", items: []Item{adenaStack(2000000)}},
		{name: "one sword carried", items: []Item{adenaStack(2000000), dualCrystalStack(dualCrystals), dualArtisan1}, want: dualSword, price: dualPair / 2},
		{name: "every ingredient carried", items: []Item{adenaStack(1000), dualCrystalStack(dualCrystals), dualArtisan1, dualArtisan2}, want: dualSword},
		{name: "a bladedancer", items: []Item{dualCrystalStack(dualCrystals)}, setup: func(b *Brain) { b.world.Self.ClassID = 34 }, want: dualSword, price: dualPair},
		{name: "a human fighter", items: []Item{adenaStack(2000000), dualCrystalStack(dualCrystals)}, setup: func(b *Brain) { b.world.Self.ClassID = 0 }},
		{name: "buying off", items: []Item{adenaStack(2000000), dualCrystalStack(dualCrystals)}, setup: func(b *Brain) { b.persona.Gear.Buy = false }},
		{name: "the row refused", items: []Item{adenaStack(2000000), dualCrystalStack(dualCrystals)}, setup: func(b *Brain) {
			b.exchange.refused = map[multisellSource]bool{b.cfg.Travel.multisellSources(dualSword)[0]: true}
		}},
		{name: "the merchant not spawned", items: []Item{adenaStack(2000000), dualCrystalStack(dualCrystals)}, setup: func(b *Brain) { b.cfg.Travel.spawnedSold = nil }},
		// Expertise C: no merchant sells the C sword, so the C dual is
		// planned only with both carried.
		{name: "C dual, no C swords", items: []Item{dualCrystalStack(300)}, setup: func(b *Brain) { dualExpertise(b, 2) }, want: dualSword, price: dualPair},
		{name: "C dual, both C swords carried", items: []Item{dualCrystalStack(300), dualC1, dualC2}, setup: func(b *Brain) { dualExpertise(b, 2) }, want: dualSwordC},
		{name: "already worn", items: []Item{adenaStack(2000000), dualCrystalStack(dualCrystals), {ObjectID: 620, TemplateID: dualSword, Count: 1, Equipped: true, BodySlot: partLRHand}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newDualBrain(t, tt.items...)
			if tt.setup != nil {
				tt.setup(b)
			}
			goal, _ := b.gearGoal()
			if tt.want == 0 {
				if slices.ContainsFunc(goal, func(id int32) bool { return id == dualSword || id == dualSwordC }) {
					t.Fatalf("gear goal = %v, want no dual", goal)
				}
				return
			}
			if !slices.Equal(goal, []int32{tt.want}) || !b.viaExchange(tt.want) {
				t.Fatalf("gear goal = %v (via 1001 %v), want %d", goal, b.viaExchange(tt.want), tt.want)
			}
			if p, ok := b.pieceCost(tt.want); !ok || p != tt.price {
				t.Fatalf("pieceCost = %d %v, want %d", p, ok, tt.price)
			}
		})
	}
}

// dualExpertise gives b Expertise at level lvl.
func dualExpertise(b *Brain, lvl int32) {
	b.world.Apply(SkillList{Skills: []KnownSkill{{ID: expertiseSkill, Level: lvl, Passive: true}}}, t0)
	b.world.Self.Level = 40
}

// TestDualStoreCheaper checks that a store listing the dual for less than
// the row takes buys it there: the market errand wants the dual, not the
// crystals.
func TestDualStoreCheaper(t *testing.T) {
	b := newDualBrain(t, adenaStack(2000000))
	b.listings.prices = map[int32]int64{crystalD: 99, dualSword: 900000}
	b.listings.items = []int32{dualSword}
	if b.viaExchange(dualSword) {
		t.Fatal("via 1001 with a store listing the dual for less")
	}
	if p := b.piecePrice(dualSword); p != 900000 {
		t.Fatalf("piecePrice = %d, want the store's", p)
	}
	if w := b.marketWants(); !slices.ContainsFunc(w, func(w want) bool { return w.Item == dualSword }) || slices.ContainsFunc(w, func(w want) bool { return w.Item == crystalD }) {
		t.Fatalf("marketWants = %+v, want the dual", w)
	}
}

// TestDualPurchases checks the ingredient purchases: the missing Crystal D
// from a store first, once the adena pays the whole row; then both swords
// at the merchant in the gear tier, whole, and never one of them while the
// adena pays only half.
func TestDualPurchases(t *testing.T) {
	shop := BuyList{Money: 0, Items: []ShopItem{{TemplateID: artisansSword, Price: 644000}}}
	tests := []struct {
		name    string
		items   []Item
		listed  bool
		crystal int32 // the Crystal D the market errand wants
		swords  int32 // the swords the shop errand buys
	}{
		{name: "crystals listed, adena pays", items: []Item{adenaStack(2000000)}, listed: true, crystal: dualCrystals},
		{name: "crystals listed, adena short", items: []Item{adenaStack(1000000)}, listed: true},
		{name: "crystals carried", items: []Item{adenaStack(2000000), dualCrystalStack(dualCrystals)}, swords: 2},
		{name: "crystals carried, one sword too", items: []Item{adenaStack(1000000), dualCrystalStack(dualCrystals), dualArtisan1}, swords: 1},
		{name: "crystals carried, adena for one sword", items: []Item{adenaStack(1000000), dualCrystalStack(dualCrystals)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newDualBrain(t, tt.items...)
			if tt.listed {
				b.listings.prices = map[int32]int64{crystalD: 99}
			}
			var crystal int32
			for _, w := range b.marketWants() {
				if w.Item == crystalD {
					crystal = w.Count
				}
				if w.Item == dualSword {
					t.Fatalf("marketWants = %+v, want no dual from a store", w)
				}
			}
			if crystal != tt.crystal {
				t.Fatalf("market wants %d Crystal D, want %d", crystal, tt.crystal)
			}
			l := shop
			l.Money = b.carried(adenaID)
			var swords int32
			for _, r := range b.buyRows(l) {
				if r.Item == artisansSword {
					if r.Count != 1 {
						t.Fatalf("buyRows row %+v, want a row a sword (non-stackable)", r)
					}
					swords += r.Count
				}
			}
			if swords != tt.swords {
				t.Fatalf("buyRows buy %d swords, want %d", swords, tt.swords)
			}
		})
	}
}

// TestDualKeeps checks the keep set: the planned dual's swords and Crystal
// D are never junk; once nothing plans the dual, a sword is.
func TestDualKeeps(t *testing.T) {
	items := []Item{adenaStack(1000), dualCrystalStack(dualCrystals), dualArtisan1}
	b := newDualBrain(t, items...)
	if j := b.junk(); len(j) != 0 {
		t.Fatalf("junk = %v, want the sword and the crystals kept", j)
	}
	if !b.keeps(crystalD) || !b.keeps(artisansSword) || b.keeps(longSword) {
		t.Fatal("keeps: want the crystals and the sword, not another sword")
	}
	b = newDualBrain(t, items...)
	b.exchange.refused = map[multisellSource]bool{b.cfg.Travel.multisellSources(dualSword)[0]: true}
	if _, ok := b.junk()[dualArtisan1.ObjectID]; !ok {
		t.Fatal("the Artisan's Sword kept with no dual planned")
	}
}

// dualPage is blacksmith 30526's first page, and dualLinkPage
// duals_01.htm.
var (
	dualPage     = NpcHtmlMessage{ObjectID: dualObj, HTML: `<html><body><a action="bypass -h npc_` + itoa(dualObj) + `_Link common/duals_01.htm">Duals</a></body></html>`}
	dualLinkPage = NpcHtmlMessage{ObjectID: dualObj, HTML: `<html><body><a action="bypass -h npc_` + itoa(dualObj) + `_multisell 1001">Exchange</a></body></html>`}
)

// dualShown is list 1001 as the server shows it at no tax: the C dual
// first, so the D dual's row id is 2.
func dualShown(crystals int32) MultiSellList {
	return MultiSellList{ListID: dualListID, Page: 1, Finished: true, Entries: []MultiSellEntry{
		{ID: 1, Products: []MultiSellItem{{ItemID: dualSwordC, Count: 1}}, Ingredients: []MultiSellItem{msIn(cSword, 1), msIn(cSword, 1), msIn(crystalD, 285)}},
		{ID: 2, Products: []MultiSellItem{{ItemID: dualSword, Count: 1}}, Ingredients: []MultiSellItem{msIn(artisansSword, 1), msIn(artisansSword, 1), msIn(crystalD, crystals)}},
	}}
}

// dualVisit starts the visit to blacksmith 30526 in sight and opens its
// first page.
func dualVisit(t *testing.T, b *Brain) {
	t.Helper()
	b.world.Apply(NPCInfo{ObjectID: dualObj, NPCID: dualSmith, Pos: Point{X: 200}}, t0)
	b.world.Target = dualObj
	if !b.startExchange(t0) || b.exchange.v.obj != dualObj {
		t.Fatalf("no visit to the blacksmith in sight: %+v", b.exchange.v)
	}
	b.handleOne(t, dualPage, t0)
}

// dualStep decides the rule at now, wants kind and payload (nil for any),
// and sends it.
func dualStep(t *testing.T, b *Brain, now time.Time, kind actionKind, payload []byte) {
	t.Helper()
	a, ok := b.ruleExchange(now)
	if !ok || a.kind != kind || payload != nil && !bytes.Equal(a.payload, payload) {
		t.Fatalf("ruleExchange = %d %v % x, want %d % x", a.kind, ok, a.payload, kind, payload)
	}
	if kind == actHold {
		return
	}
	if sent, err := b.send(a, now); err != nil || !sent {
		t.Fatalf("send = %v, %v", sent, err)
	}
}

// dualReadyItems carry every ingredient of the D dual.
func dualReadyItems() []Item {
	return []Item{adenaStack(100000), dualCrystalStack(dualCrystals), dualArtisan1, dualArtisan2}
}

// TestDualExchange walks an exchange on the MS2 driver: the duals link,
// the list, the D dual's row chosen by product and ingredients for one
// unit through the multisell gate, the visit's end once the dual came,
// and the gear errand wearing it.
func TestDualExchange(t *testing.T) {
	b := newDualBrain(t, dualReadyItems()...)
	if _, ok := b.exchangeReady(); !ok {
		t.Fatal("no exchange ready with every ingredient carried")
	}
	dualVisit(t, b)
	dualStep(t, b, at(time.Second), actBypass, botwire.EncodeRequestBypassToServer(npcBypass(dualObj, "Link common/duals_01.htm")))
	dualStep(t, b, at(1500*time.Millisecond), actHold, nil)
	b.handleOne(t, dualLinkPage, at(2*time.Second))
	dualStep(t, b, at(2*time.Second), actBypass, botwire.EncodeRequestBypassToServer(npcBypass(dualObj, "multisell 1001")))
	dualStep(t, b, at(2500*time.Millisecond), actHold, nil)
	b.handleOne(t, dualShown(dualCrystals), at(3*time.Second))
	dualStep(t, b, at(3*time.Second), actMultiSellChoose, botwire.EncodeMultiSellChoose(dualListID, 2, 1))
	dualStep(t, b, at(3500*time.Millisecond), actHold, nil)
	made := Item{ObjectID: 630, TemplateID: dualSword, Count: 1, BodySlot: partLRHand}
	b.handleOne(t, InventoryUpdate{Changes: []ItemChange{
		{State: ItemRemoved, Item: dualArtisan1},
		{State: ItemRemoved, Item: dualArtisan2},
		{State: ItemRemoved, Item: dualCrystalStack(dualCrystals)},
		{State: ItemAdded, Item: made},
	}}, at(4*time.Second))
	b.handleOne(t, SystemMessage{ID: msgTradedWithNpc}, at(4*time.Second))
	if a, ok := b.ruleExchange(at(5 * time.Second)); ok || b.exchange.v.active() || !b.exchange.restUntil.Equal(at(5*time.Second+shopRetry)) {
		t.Fatalf("after the exchange: ruleDual = %d %v, visit %+v, rest until %v", a.kind, ok, b.exchange.v, b.exchange.restUntil)
	}
	if _, ok := b.exchangeReady(); ok {
		t.Fatal("an exchange ready with the dual carried")
	}
	a, ok := b.ruleGear(at(6 * time.Second))
	if !ok || !bytes.Equal(a.payload, botwire.EncodeUseItem(made.ObjectID)) {
		t.Fatalf("ruleGear = %d %v % x, want the dual worn", a.kind, ok, a.payload)
	}
}

// TestDualExchangeEnds checks the visits that trade nothing: a refusal or
// a list without the row refuses the row for good, the dual no longer
// planned; a row asking more Crystal D than planned shuns the blacksmith.
func TestDualExchangeEnds(t *testing.T) {
	tests := []struct {
		name     string
		crystals int32
		msg      int32
		refused  bool
	}{
		{name: "refused", crystals: dualCrystals, msg: msgNotEnoughItems, refused: true},
		{name: "no such row", crystals: dualCrystals, refused: true},
		{name: "more crystals shown", crystals: dualCrystals + 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newDualBrain(t, append(dualReadyItems(), dualCrystalStack(dualCrystals+1))...)
			dualVisit(t, b)
			dualStep(t, b, at(time.Second), actBypass, nil)
			b.handleOne(t, dualLinkPage, at(2*time.Second))
			dualStep(t, b, at(2*time.Second), actBypass, nil)
			shown := dualShown(tt.crystals)
			if tt.name == "no such row" {
				shown.Entries = shown.Entries[:1]
			}
			b.handleOne(t, shown, at(3*time.Second))
			end := at(3 * time.Second)
			if tt.msg != 0 {
				dualStep(t, b, end, actMultiSellChoose, nil)
				b.handleOne(t, SystemMessage{ID: tt.msg}, at(3500*time.Millisecond))
				end = at(4 * time.Second)
			}
			if a, ok := b.ruleExchange(end); ok || b.exchange.v.active() {
				t.Fatalf("ruleExchange = %d %v, visit %+v, want it over", a.kind, ok, b.exchange.v)
			}
			if !b.exchange.shunned.held(dualSmith, end) || !b.exchange.restUntil.Equal(end.Add(exchangeRest)) {
				t.Fatalf("blacksmith shunned %v, rest until %v, want both", b.exchange.shunned.held(dualSmith, end), b.exchange.restUntil)
			}
			goal, _ := b.gearGoal()
			if planned := slices.Contains(goal, dualSword); planned == tt.refused {
				t.Fatalf("gear goal %v after the visit, want the dual planned %v", goal, !tt.refused)
			}
		})
	}
}
