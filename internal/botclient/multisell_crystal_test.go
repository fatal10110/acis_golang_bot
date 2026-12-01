package botclient

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Templates and objects of the crystal-priced exchange tests (MS5):
// Galladucci's luxury list 300974001 making the C sword from Crystal C and
// D, opened from merchant 30097's first page.
const (
	luxuryMerchant int32 = 30097
	luxuryObj            = int32(0x20000070)
	luxuryC              = 5
	luxuryD              = 25
)

var luxuryListID = botwire.MultiSellListID(luxuryLists[0])

// crystalRefs are the reference prices of Crystal D and C (datapack
// items/1400-1499.xml): a merchant pays half.
var crystalRefs = map[int32]int32{crystalD: 650, crystalC: 3000}

// newLuxuryBrain is newDualBrain's bot as a level 40 Human Fighter (sword
// and blunt) with Expertise C, the crystals' reference prices known, and
// Galladucci's list making the C sword, opened by merchant 30097 spawned
// at (3000, 0).
func newLuxuryBrain(t *testing.T, items ...Item) *Brain {
	t.Helper()
	b := newDualBrain(t, items...)
	dualExpertise(b, 2)
	b.world.Self.ClassID = 0
	m := b.cfg.Travel
	m.prices = crystalRefs
	row := datapack.MultisellRow{
		Ingredients: []datapack.MultisellItem{{ItemID: crystalC, Count: luxuryC}, {ItemID: crystalD, Count: luxuryD}},
		Products:    []datapack.MultisellItem{{ItemID: cSword, Count: 1}},
	}
	list := &multisellList{
		name: luxuryLists[0], id: luxuryListID, rows: []datapack.MultisellRow{row},
		reach: []multisellReach{{npc: luxuryMerchant, bypasses: []string{"multisell " + luxuryLists[0]}}},
	}
	m.multisells[cSword] = []multisellSource{{list: list}}
	m.luxuryGear = indexExchangeGear(m.multisells, m.gear, luxuryLists...)
	m.spawns[luxuryMerchant] = []Point{{X: 3000}}
	return b
}

func crystalCStack(n int32) Item { return Item{ObjectID: 601, TemplateID: crystalC, Count: n} }

// TestHeldCrystalCost checks a carried crystal's opportunity cost (owner
// question 3): the sale given up, the higher of its market price and a
// merchant's, half the reference price.
func TestHeldCrystalCost(t *testing.T) {
	tests := []struct {
		name   string
		item   int32
		ref    int32
		listed int64
		want   int64
	}{
		{name: "D unlisted", item: crystalD, ref: 650, want: 325},
		{name: "D listed under the merchant's", item: crystalD, ref: 650, listed: 99, want: 325},
		{name: "D listed above the merchant's", item: crystalD, ref: 650, listed: 400, want: 400},
		{name: "C unlisted", item: crystalC, ref: 3000, want: 1500},
		{name: "C listed", item: crystalC, ref: 3000, listed: 2000, want: 2000},
		{name: "no reference price, unlisted", item: crystalC},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newDualBrain(t)
			b.cfg.Travel.prices = map[int32]int32{tt.item: tt.ref}
			b.listings.prices = map[int32]int64{tt.item: tt.listed}
			if got := b.heldCrystalCost(tt.item); got != tt.want {
				t.Fatalf("heldCrystalCost = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestIndexLuxuryGear checks the luxury lists' products join the pieces
// the gear plan ranks, and list 1001's do not.
func TestIndexLuxuryGear(t *testing.T) {
	b := newLuxuryBrain(t)
	m := b.cfg.Travel
	if !slices.Equal(m.luxuryGear, []int32{cSword}) {
		t.Fatalf("luxuryGear = %v, want the C sword", m.luxuryGear)
	}
	if !slices.Contains(b.planPieces(), cSword) {
		t.Fatalf("planPieces = %v, want the C sword", b.planPieces())
	}
}

// TestShippedLuxuryGear checks the shipped luxury lists' rows are all
// exchange recipes: Galladucci's 15 C weapons and Alexandria's 23 pieces,
// no dual sword among them.
func TestShippedLuxuryGear(t *testing.T) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	m, err := shippedTravel()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(m.luxuryGear) != 15+23 || !slices.Contains(m.luxuryGear, 71) || slices.Contains(m.luxuryGear, 2516) {
		t.Fatalf("luxuryGear = %v, want the 38 products with the Flamberge (71)", m.luxuryGear)
	}
}

// TestLuxuryPlan checks the crystal prices of a luxury exchange (owner
// question 3): carried crystals at their opportunity cost, missing ones at
// their market price; a missing crystal no store lists leaves the row
// unpriced and the exchange unplanned.
func TestLuxuryPlan(t *testing.T) {
	tests := []struct {
		name   string
		items  []Item
		listed map[int32]int64
		setup  func(b *Brain)
		price  int64 // 0: not planned
		store  bool  // a store lists the sword for less: planned, not exchanged
	}{
		{name: "crystals listed", listed: map[int32]int64{crystalC: 1000, crystalD: 300}, price: luxuryC*1000 + luxuryD*300},
		{name: "crystals carried", items: []Item{crystalCStack(luxuryC), dualCrystalStack(luxuryD)}, price: luxuryC*1500 + luxuryD*325},
		{name: "crystals carried, listed above the merchant's", items: []Item{crystalCStack(luxuryC), dualCrystalStack(luxuryD)}, listed: map[int32]int64{crystalC: 2000, crystalD: 400}, price: luxuryC*2000 + luxuryD*400},
		{name: "Crystal C carried, Crystal D listed", items: []Item{crystalCStack(luxuryC)}, listed: map[int32]int64{crystalD: 300}, price: luxuryC*1500 + luxuryD*300},
		{name: "some Crystal C carried, the rest listed", items: []Item{crystalCStack(2)}, listed: map[int32]int64{crystalC: 1000, crystalD: 300}, price: 2*1500 + (luxuryC-2)*1000 + luxuryD*300},
		{name: "Crystal C unpriced", items: []Item{crystalCStack(luxuryC - 1)}, listed: map[int32]int64{crystalD: 300}},
		{name: "Crystal D unpriced", items: []Item{crystalCStack(luxuryC)}},
		{name: "no crystals, none listed"},
		{name: "buying off", listed: map[int32]int64{crystalC: 1000, crystalD: 300}, setup: func(b *Brain) { b.persona.Gear.Buy = false }},
		{name: "the row refused", listed: map[int32]int64{crystalC: 1000, crystalD: 300}, setup: func(b *Brain) {
			b.exchange.refused = map[multisellSource]bool{b.cfg.Travel.multisellSources(cSword)[0]: true}
		}},
		{name: "a store lists the sword for less", listed: map[int32]int64{crystalC: 1000, crystalD: 300, cSword: 10000}, setup: func(b *Brain) { b.listings.items = []int32{cSword} }, price: 10000, store: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newLuxuryBrain(t, tt.items...)
			b.listings.prices = tt.listed
			if tt.setup != nil {
				tt.setup(b)
			}
			ids, _ := b.gearPlan()
			if tt.price == 0 {
				if slices.Contains(ids, cSword) || b.viaExchange(cSword) {
					t.Fatalf("gear plan = %v (via an exchange %v), want no C sword", ids, b.viaExchange(cSword))
				}
				return
			}
			if !slices.Contains(ids, cSword) || b.viaExchange(cSword) == tt.store {
				t.Fatalf("gear plan = %v (via an exchange %v), want the C sword", ids, b.viaExchange(cSword))
			}
			if p, ok := b.pieceCost(cSword); !ok || p != tt.price {
				t.Fatalf("pieceCost = %d %v, want %d", p, ok, tt.price)
			}
		})
	}
}

// TestLuxuryPurchases checks the market errand buys the missing crystals
// of a planned luxury exchange, once the adena past the gear floor pays
// them all, and that the keep set holds both crystals.
func TestLuxuryPurchases(t *testing.T) {
	tests := []struct {
		name  string
		items []Item
		c, d  int32 // the crystals the market errand wants
	}{
		{name: "adena pays", items: []Item{adenaStack(2000000)}, c: luxuryC, d: luxuryD},
		{name: "some Crystal C carried", items: []Item{adenaStack(2000000), crystalCStack(2)}, c: luxuryC - 2, d: luxuryD},
		{name: "adena short", items: []Item{adenaStack(5000)}},
		{name: "every crystal carried", items: []Item{adenaStack(2000000), crystalCStack(luxuryC), dualCrystalStack(luxuryD)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newLuxuryBrain(t, tt.items...)
			b.listings.prices = map[int32]int64{crystalC: 1000, crystalD: 300}
			if goal, _ := b.gearGoal(); !slices.Equal(goal, []int32{cSword}) {
				t.Fatalf("gear goal = %v, want the C sword", goal)
			}
			var c, d int32
			for _, w := range b.marketWants() {
				switch w.Item {
				case crystalC:
					c = w.Count
				case crystalD:
					d = w.Count
				case cSword:
					t.Fatalf("marketWants = %+v, want no sword from a store", w)
				}
			}
			if c != tt.c || d != tt.d {
				t.Fatalf("market wants %d Crystal C and %d D, want %d and %d", c, d, tt.c, tt.d)
			}
			if !b.keeps(crystalC) || !b.keeps(crystalD) {
				t.Fatal("keeps: want both crystals of the planned exchange")
			}
		})
	}
}

// TestDualStoreWeapons checks the C×C dual (#890's amendment): no merchant
// sells the C sword, so the row prices it at its market price and the
// market errand buys it, both units in one want, once the adena past the
// gear floor pays them; the gear tier buys nothing at merchants.
func TestDualStoreWeapons(t *testing.T) {
	const swordPrice = 700000
	tests := []struct {
		name   string
		items  []Item
		listed bool
		price  int64 // 0: the C dual not planned
		want   int32 // the C swords the market errand wants
	}{
		{name: "both swords listed", items: []Item{adenaStack(2000000), dualCrystalStack(285)}, listed: true, price: 2 * swordPrice, want: 2},
		{name: "one sword carried", items: []Item{adenaStack(2000000), dualCrystalStack(285), dualC1}, listed: true, price: swordPrice, want: 1},
		{name: "adena short", items: []Item{adenaStack(1000000), dualCrystalStack(285)}, listed: true, price: 2 * swordPrice},
		{name: "swords unlisted", items: []Item{adenaStack(2000000), dualCrystalStack(285)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newDualBrain(t, tt.items...)
			dualExpertise(b, 2)
			if tt.listed {
				b.listings.prices = map[int32]int64{cSword: swordPrice}
			}
			goal, _ := b.gearGoal()
			if tt.price == 0 {
				if slices.Contains(goal, dualSwordC) {
					t.Fatalf("gear goal = %v, want no C dual", goal)
				}
				return
			}
			if !slices.Equal(goal, []int32{dualSwordC}) || !b.viaExchange(dualSwordC) {
				t.Fatalf("gear goal = %v (via an exchange %v), want the C dual", goal, b.viaExchange(dualSwordC))
			}
			if p, ok := b.pieceCost(dualSwordC); !ok || p != tt.price {
				t.Fatalf("pieceCost = %d %v, want %d", p, ok, tt.price)
			}
			var swords int32
			for _, w := range b.marketWants() {
				if w.Item == cSword {
					swords = w.Count
				}
			}
			if swords != tt.want {
				t.Fatalf("market wants %d C swords, want %d", swords, tt.want)
			}
			if rows := b.exchangeWants(); len(rows) != 0 {
				t.Fatalf("exchangeWants = %+v, want no merchant buy", rows)
			}
			if slices.Contains(tt.items, dualC1) && !b.keeps(cSword) {
				t.Fatal("keeps: want the carried C sword of the planned dual")
			}
		})
	}
}

// luxuryPage is Galladucci's first page, linking the list.
var luxuryPage = NpcHtmlMessage{ObjectID: luxuryObj, HTML: `<html><body><a action="bypass -h npc_` + itoa(luxuryObj) + `_multisell 300974001">Trade</a></body></html>`}

// luxuryShown is the list as the server shows it, Crystal C at c.
func luxuryShown(c int32) MultiSellList {
	return MultiSellList{ListID: luxuryListID, Page: 1, Finished: true, Entries: []MultiSellEntry{
		{ID: 1, Products: []MultiSellItem{{ItemID: cSword, Count: 1}}, Ingredients: []MultiSellItem{msIn(crystalC, c), msIn(crystalD, luxuryD)}},
	}}
}

// TestLuxuryExchange walks a luxury exchange on the exchange errand: the
// list's link, the row chosen by product and crystals for one unit; a row
// showing more Crystal C than planned is never chosen and shuns the
// merchant.
func TestLuxuryExchange(t *testing.T) {
	tests := []struct {
		name   string
		shownC int32
		choose bool
	}{
		{name: "the planned row", shownC: luxuryC, choose: true},
		{name: "more Crystal C shown", shownC: luxuryC + 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newLuxuryBrain(t, adenaStack(1000), crystalCStack(luxuryC+1), dualCrystalStack(luxuryD))
			o, ok := b.exchangeReady()
			if !ok || o.item != cSword || o.crystals != [2]int64{luxuryD, luxuryC} {
				t.Fatalf("exchangeReady = %+v %v, want the C sword for its crystals", o, ok)
			}
			b.world.Apply(NPCInfo{ObjectID: luxuryObj, NPCID: luxuryMerchant, Pos: Point{X: 200}}, t0)
			b.world.Target = luxuryObj
			if !b.startExchange(t0) || b.exchange.v.obj != luxuryObj {
				t.Fatalf("no visit to the merchant in sight: %+v", b.exchange.v)
			}
			b.handleOne(t, luxuryPage, t0)
			dualStep(t, b, at(time.Second), actBypass, botwire.EncodeRequestBypassToServer(npcBypass(luxuryObj, "multisell 300974001")))
			dualStep(t, b, at(1500*time.Millisecond), actHold, nil)
			b.handleOne(t, luxuryShown(tt.shownC), at(2*time.Second))
			if tt.choose {
				dualStep(t, b, at(2*time.Second), actMultiSellChoose, botwire.EncodeMultiSellChoose(luxuryListID, 1, 1))
				return
			}
			end := at(2 * time.Second)
			if a, ok := b.ruleExchange(end); ok || b.exchange.v.active() || !b.exchange.shunned.held(luxuryMerchant, end) {
				t.Fatalf("ruleExchange = %d %v, visit %+v, want it over and the merchant shunned", a.kind, ok, b.exchange.v)
			}
		})
	}
}

// TestLuxuryWorkshopCrystals checks a workshop's crystals between its
// recipes, a planned luxury exchange and its sell store: the exchange
// takes only the crystals past what the learned targets' chains take
// (freeCrystals), and the store lists only the ones neither takes
// (spareCrystals), so it never sells what the market errand buys back.
func TestLuxuryWorkshopCrystals(t *testing.T) {
	const reserve = 3 // Crystal C the workshop's learned targets take
	tests := []struct {
		name    string
		c       int32 // Crystal C carried
		listed  map[int32]int64
		setup   func(b *Brain)
		planned bool
		short   int64 // Crystal C the exchange buys
		spare   int64 // Crystal C the sell store lists
	}{
		{name: "the exchange's crystals past the recipes'", c: luxuryC + reserve, planned: true},
		{name: "the recipes' crystals are not the exchange's", c: luxuryC + 1, listed: map[int32]int64{crystalC: 1000, crystalD: 300}, planned: true, short: 2},
		{name: "the recipes' crystals unlisted leave the exchange unpriced", c: luxuryC + 1, spare: luxuryC - 2},
		{name: "crystals past both are spare", c: luxuryC + reserve + 2, planned: true, spare: 2},
		{name: "buying off", c: luxuryC + reserve, setup: func(b *Brain) { b.persona.Gear.Buy = false }, spare: luxuryC},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newLuxuryBrain(t, crystalCStack(tt.c), dualCrystalStack(luxuryD))
			b.listings.prices = tt.listed
			if tt.setup != nil {
				tt.setup(b)
			}
			b.persona.Workshop.TownMax = 1
			b.cfg.Travel.recipes = map[int32]datapack.Recipe{}
			b.workshopKeep()
			b.ws.keep.crystals = map[int32]int64{crystalC: reserve}
			o, ok := b.plannedExchange()
			if ok != tt.planned || o.short[1] != tt.short {
				t.Fatalf("planned exchange %v short %v, want %v short %d Crystal C", ok, o.short, tt.planned, tt.short)
			}
			if got := b.spareCrystals(crystalC); got != tt.spare {
				t.Errorf("spare Crystal C = %d, want %d", got, tt.spare)
			}
			if want := int64(0); tt.planned && b.spareCrystals(crystalD) != want {
				t.Errorf("spare Crystal D = %d, want none: the exchange takes them", b.spareCrystals(crystalD))
			}
		})
	}
}

// TestLuxurySetSpend checks a set piece a luxury list makes from carried
// crystals: it takes no adena, so the adena tests (set planning, saves)
// weigh what the set still takes (spend), not the crystals' forgone sale,
// which only the worth tests weigh (price).
func TestLuxurySetSpend(t *testing.T) {
	products := slices.DeleteFunc(slices.Clone(setShop), func(p datapack.Product) bool { return p.ItemID == setChest })
	b := newSetBrain(t, products, adenaStack(12000), crystalCStack(luxuryC), dualCrystalStack(luxuryD))
	m := b.cfg.Travel
	m.prices = crystalRefs
	const alexandria int32 = 30098
	list := &multisellList{
		name: luxuryLists[1], id: botwire.MultiSellListID(luxuryLists[1]),
		rows: []datapack.MultisellRow{{
			Ingredients: []datapack.MultisellItem{{ItemID: crystalC, Count: luxuryC}, {ItemID: crystalD, Count: luxuryD}},
			Products:    []datapack.MultisellItem{{ItemID: setChest, Count: 1}},
		}},
		reach: []multisellReach{{npc: alexandria, bypasses: []string{"multisell " + luxuryLists[1]}}},
	}
	m.multisells = map[int32][]multisellSource{setChest: {{list: list}}}
	m.luxuryGear = indexExchangeGear(m.multisells, m.gear, luxuryLists...)
	m.spawns[alexandria] = []Point{{X: 3000}}

	pair := []int32{setChest, setLegs}
	if got, want := b.spend(pair), int64(800); got != want {
		t.Fatalf("spend = %d, want %d: the legs' base price alone", got, want)
	}
	if got, want := b.price(pair), int64(800+luxuryC*1500+luxuryD*325); got != want {
		t.Fatalf("price = %d, want %d: the crystals at their opportunity cost", got, want)
	}
	if !b.saves(pair, 1000, nil) {
		t.Error("saves = false, want the set within reach of the adena")
	}
	if _, set := b.gearPlan(); !slices.Contains(set, setChest) || !slices.Contains(set, setLegs) {
		t.Fatalf("planned set = %v, want the luxury chest and the legs", set)
	}
}
