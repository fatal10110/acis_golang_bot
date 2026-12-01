package botclient

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Templates and objects of the shadow rental tests: C-grade shadow
// weapons a human fighter wields (a sword) and does not (a dual), a
// permanent C sword no merchant sells, between the D sword and the shadow
// one, and one above the shadow one.
const (
	shadowSword   int32 = 8820
	shadowDual    int32 = 8837
	shadowHelmet  int32 = 8850
	cSword        int32 = 70
	cGreatSword   int32 = 71
	shadowNPC     int32 = 30084
	shadowObj           = int32(0x20000050)
	shadowPrice         = 87600
	shadowTax           = 4380
	shadowBand          = 42
	shadowWornObj       = int32(301)
)

var shadowTemplates = map[int32]datapack.Item{
	shadowSword:  {ID: shadowSword, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Grade: 2, Duration: 300, Stats: datapack.Stats{PAtk: 107, MAtk: 61, PAtkSpd: 379}},
	shadowDual:   {ID: shadowDual, Type: "Weapon", BodyPart: "lrhand", Kind: "DUAL", Grade: 2, Duration: 300, Stats: datapack.Stats{PAtk: 148, MAtk: 68, PAtkSpd: 325}},
	shadowHelmet: {ID: shadowHelmet, Type: "Armor", BodyPart: "head", Grade: 2, Duration: 300, Stats: datapack.Stats{PDef: 40}},
	cSword:       {ID: cSword, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Grade: 2, Price: 1000000, Stats: datapack.Stats{PAtk: 80, MAtk: 50, PAtkSpd: 379}},
	cGreatSword:  {ID: cGreatSword, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Grade: 2, Price: 2000000, Stats: datapack.Stats{PAtk: 130, MAtk: 70, PAtkSpd: 379}},
}

var shadowListID = botwire.MultiSellListID("319463001")

// shadowRow is the shadow list's row of product for 87600 adena, the
// castle tax on it.
func shadowRow(product int32) datapack.MultisellRow {
	return datapack.MultisellRow{
		Ingredients: []datapack.MultisellItem{{ItemID: adenaID, Count: shadowPrice}, {ItemID: adenaID, Count: shadowPrice, TaxIngredient: true}},
		Products:    []datapack.MultisellItem{{ItemID: product, Count: 1}},
	}
}

// newShadowBrain is a level 42 human fighter with Expertise C carrying
// items at the origin, on newGearBrain's travel map (merchant 30001's
// gearShop, its best weapon the D Artisan's Sword) with the shadow
// templates and list 319463001, opened by merchant 30084 spawned at
// (3000, 0) for levels 40 to 45, making the shadow sword and the shadow
// dual.
func newShadowBrain(t *testing.T, items ...Item) *Brain {
	t.Helper()
	b := newGearBrain(t, 2, items...)
	b.persona.Gear.Classes = defaultGearClasses()
	b.world.Self.ClassID, b.world.Self.Level = 0, shadowBand
	m := b.cfg.Travel
	all := make(map[int32]datapack.Item, len(gearTemplates)+len(shadowTemplates))
	for _, src := range []map[int32]datapack.Item{gearTemplates, shadowTemplates} {
		for id, it := range src {
			all[id] = it
		}
	}
	m.gear, m.shopGear = indexGear(all, m.cheapest)
	m.shadows, m.shadowWeapons = indexShadows(all), indexShadowWeapons(all)
	list := &multisellList{
		name: "319463001", id: shadowListID, applyTaxes: true,
		rows:  []datapack.MultisellRow{shadowRow(shadowDual), shadowRow(shadowSword)},
		reach: []multisellReach{{npc: shadowNPC, bypasses: []string{"Multisell_Shadow", "multisell 319463001"}, minLevel: 40, maxLevel: 45}},
	}
	m.multisells = map[int32][]multisellSource{shadowDual: {{list: list, entry: 0}}, shadowSword: {{list: list, entry: 1}}}
	m.spawns[shadowNPC] = []Point{{X: 3000}}
	return b
}

// Carried gear of the shadow tests.
var (
	shWornArtisan  = Item{ObjectID: 220, TemplateID: artisansSword, Count: 1, Equipped: true, BodySlot: partRHand, ManaLeft: -1}
	shKeptArtisan  = Item{ObjectID: 220, TemplateID: artisansSword, Count: 1, BodySlot: partRHand, ManaLeft: -1}
	shWornLong     = Item{ObjectID: 221, TemplateID: longSword, Count: 1, Equipped: true, BodySlot: partRHand, ManaLeft: -1}
	shCarriedLong  = Item{ObjectID: 221, TemplateID: longSword, Count: 1, BodySlot: partRHand, ManaLeft: -1}
	shCarriedC     = Item{ObjectID: 222, TemplateID: cSword, Count: 1, BodySlot: partRHand, ManaLeft: -1}
	shCarriedGreat = Item{ObjectID: 223, TemplateID: cGreatSword, Count: 1, BodySlot: partRHand, ManaLeft: -1}
)

// wornShadow is the shadow sword worn with mana minutes left; spareShadow
// one carried unworn.
func wornShadow(mana int32) Item {
	return Item{ObjectID: shadowWornObj, TemplateID: shadowSword, Count: 1, Equipped: true, BodySlot: partRHand, ManaLeft: mana}
}

func spareShadow() Item {
	return Item{ObjectID: 302, TemplateID: shadowSword, Count: 1, BodySlot: partRHand, ManaLeft: 300}
}

func TestIndexShadowWeapons(t *testing.T) {
	got := indexShadowWeapons(shadowTemplates)
	if len(got) != 2 {
		t.Fatalf("shadow weapons = %v, want the sword and the dual only", got)
	}
	if g := got[shadowDual]; g.kind != "DUAL" || g.part != partLRHand || g.grade != 2 {
		t.Errorf("shadow dual = %+v", g)
	}
	if _, ok := got[shadowHelmet]; ok {
		t.Error("a shadow helmet indexed as a weapon")
	}
}

// TestShadowRental checks when the bot rents a shadow weapon: only with no
// permanent weapon upgrade carried, affordable or within reach, a weapon
// of a type its class wields that beats its own, a list of its level, the
// adena past the gear floor paying it, and no live shadow weapon held but
// a worn one under its renewal mana.
func TestShadowRental(t *testing.T) {
	adena := func(n int32) Item { return adenaStack(n) }
	tests := []struct {
		name  string
		items []Item
		setup func(b *Brain)
		want  int32
	}{
		{name: "no upgrade near", items: []Item{adena(200000), shWornArtisan}, want: shadowSword},
		{name: "unarmed", items: []Item{adena(200000)}},
		{name: "an affordable upgrade", items: []Item{adena(1000000), shWornLong}},
		{name: "an upgrade within reach", items: []Item{adena(400000), shWornLong}},
		{name: "an upgrade carried", items: []Item{adena(200000), shWornLong, shKeptArtisan}},
		{name: "too few adena past the floor", items: []Item{adena(90000), shWornArtisan}},
		{name: "past the floor", items: []Item{adena(97600), shWornArtisan}, want: shadowSword},
		{name: "own weapon beats it", items: []Item{adena(200000), {ObjectID: 223, TemplateID: cGreatSword, Count: 1, Equipped: true, BodySlot: partRHand}}},
		{name: "the policy off", items: []Item{adena(200000), shWornArtisan}, setup: func(b *Brain) { b.persona.Gear.Shadow = false }},
		{name: "under the band", items: []Item{adena(200000), shWornArtisan}, setup: func(b *Brain) { b.world.Self.Level = 39 }},
		{name: "over the band", items: []Item{adena(200000), shWornArtisan}, setup: func(b *Brain) { b.world.Self.Level = 46 }},
		{name: "a dual class", items: []Item{adena(200000)}, setup: func(b *Brain) { b.world.Self.ClassID = 2 }, want: shadowDual},
		{name: "a mystic", items: []Item{adena(200000)}, setup: func(b *Brain) { b.world.Self.ClassID = classHumanMystic }},
		{name: "worn, mana left", items: []Item{adena(200000), shKeptArtisan, wornShadow(200)}},
		{name: "worn, renewal due", items: []Item{adena(200000), shKeptArtisan, wornShadow(100)}, want: shadowSword},
		{name: "renewal carried", items: []Item{adena(200000), shKeptArtisan, wornShadow(100), spareShadow()}},
		{name: "one carried unworn", items: []Item{adena(200000), shWornArtisan, spareShadow()}},
		// The C sword is the weapon kept, the D one junk: no upgrade.
		{name: "worn, renewal due, a better permanent sword carried", items: []Item{adena(200000), shKeptArtisan, shCarriedC, wornShadow(100)}, want: shadowSword},
		{name: "worn, renewal due, the shadow sword beaten", items: []Item{adena(200000), shCarriedGreat, wornShadow(100)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newShadowBrain(t, tt.items...)
			if tt.setup != nil {
				tt.setup(b)
			}
			o, ok := b.rental(t0)
			if ok != (tt.want != 0) || o.item != tt.want {
				t.Fatalf("rental = %+v %v, want %d", o, ok, tt.want)
			}
			if ok && o.price != shadowPrice {
				t.Fatalf("price %d, want %d before the tax", o.price, shadowPrice)
			}
		})
	}
}

// shadowPage is merchant 30084's first page, and shadowBandPage the
// Multisell_Shadow page of levels 40 to 45.
var (
	shadowPage     = NpcHtmlMessage{ObjectID: shadowObj, HTML: `<html><body><a action="bypass -h npc_` + itoa(shadowObj) + `_Buy 25">Buy</a><a action="bypass -h npc_` + itoa(shadowObj) + `_Multisell_Shadow">Shadow</a></body></html>`}
	shadowBandPage = NpcHtmlMessage{ObjectID: shadowObj, HTML: `<html><body><a action="bypass -h npc_` + itoa(shadowObj) + `_multisell 319463001">Purchase</a></body></html>`}
)

// shadowList is list 319463001 as the server shows it: the castle tax
// added in adena.
func shadowList(tax int32) MultiSellList {
	in := []MultiSellItem{msIn(adenaID, shadowPrice)}
	if tax > 0 {
		in = append(in, msIn(adenaID, tax))
	}
	return MultiSellList{ListID: shadowListID, Page: 1, Finished: true, Entries: []MultiSellEntry{
		{ID: 1, Products: []MultiSellItem{{ItemID: shadowDual, Count: 1}}, Ingredients: in},
		{ID: 2, Products: []MultiSellItem{{ItemID: shadowSword, Count: 1}}, Ingredients: in},
	}}
}

// shadowVisit starts the visit to merchant 30084 in sight and opens its
// first page.
func shadowVisit(t *testing.T, b *Brain) {
	t.Helper()
	b.world.Apply(NPCInfo{ObjectID: shadowObj, NPCID: shadowNPC, Pos: Point{X: 200}}, t0)
	b.world.Target = shadowObj
	if !b.startShadow(t0) || b.shadow.v.obj != shadowObj {
		t.Fatalf("no visit to the merchant in sight: %+v", b.shadow.v)
	}
	b.handleOne(t, shadowPage, t0)
}

// shadowStep decides the rule at now, wants kind and payload (nil for any),
// and sends it.
func shadowStep(t *testing.T, b *Brain, now time.Time, kind actionKind, payload []byte) {
	t.Helper()
	a, ok := b.ruleShadow(now)
	if !ok || a.kind != kind || payload != nil && !bytes.Equal(a.payload, payload) {
		t.Fatalf("ruleShadow = %d %v % x, want %d % x", a.kind, ok, a.payload, kind, payload)
	}
	if kind == actHold {
		return
	}
	if sent, err := b.send(a, now); err != nil || !sent {
		t.Fatalf("send = %v, %v", sent, err)
	}
}

// TestShadowRentalVisit walks a rental: the Multisell_Shadow link, the
// band's list, the shadow sword's row chosen by product and ingredients
// for one unit, then the visit's end once the sword came, and the gear
// errand wearing it, the D sword it replaced kept, not junk.
func TestShadowRentalVisit(t *testing.T) {
	b := newShadowBrain(t, adenaStack(200000), shWornArtisan)
	shadowVisit(t, b)
	shadowStep(t, b, at(time.Second), actBypass, botwire.EncodeRequestBypassToServer(npcBypass(shadowObj, "Multisell_Shadow")))
	shadowStep(t, b, at(1500*time.Millisecond), actHold, nil)
	b.handleOne(t, shadowBandPage, at(2*time.Second))
	shadowStep(t, b, at(2*time.Second), actBypass, botwire.EncodeRequestBypassToServer(npcBypass(shadowObj, "multisell 319463001")))
	shadowStep(t, b, at(2500*time.Millisecond), actHold, nil)
	b.handleOne(t, shadowList(shadowTax), at(3*time.Second))
	shadowStep(t, b, at(3*time.Second), actMultiSellChoose, botwire.EncodeMultiSellChoose(shadowListID, 2, 1))
	shadowStep(t, b, at(3500*time.Millisecond), actHold, nil)
	rented := spareShadow()
	b.handleOne(t, InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: rented}, {State: ItemModified, Item: adenaStack(200000 - shadowPrice - shadowTax)}}}, at(4*time.Second))
	b.handleOne(t, SystemMessage{ID: msgTradedWithNpc}, at(4*time.Second))
	if a, ok := b.ruleShadow(at(5 * time.Second)); ok || b.shadow.v.active() || !b.shadow.restUntil.Equal(at(5*time.Second+shopRetry)) {
		t.Fatalf("after the rental: ruleShadow = %d %v, visit %+v, rest until %v", a.kind, ok, b.shadow.v, b.shadow.restUntil)
	}
	if _, ok := b.rental(at(6 * time.Second)); ok {
		t.Fatal("a second rental due with one carried")
	}
	a, ok := b.ruleGear(at(6 * time.Second))
	if !ok || !bytes.Equal(a.payload, botwire.EncodeUseItem(rented.ObjectID)) {
		t.Fatalf("ruleGear = %d %v % x, want the shadow sword worn", a.kind, ok, a.payload)
	}
	worn := rented
	worn.Equipped = true
	b.handleOne(t, InventoryUpdate{Changes: []ItemChange{{State: ItemModified, Item: shKeptArtisan}, {State: ItemModified, Item: worn}}}, at(7*time.Second))
	if a, ok := b.ruleGear(at(8 * time.Second)); ok {
		t.Fatalf("ruleGear = %d % x with the shadow sword worn, want nothing", a.kind, a.payload)
	}
	if j := b.junk(); len(j) != 0 {
		t.Fatalf("junk = %v, want the kept sword and the shadow one kept", j)
	}
}

// TestShadowRentalEnds checks the visits that rent nothing: a refusal of
// the choice, and a castle tax that takes the shown price past the adena
// over the floor; either shuns the merchant and rests shadowRest.
func TestShadowRentalEnds(t *testing.T) {
	tests := []struct {
		name  string
		adena int32
		tax   int32
		msg   int32
	}{
		{name: "refused", adena: 200000, tax: shadowTax, msg: msgNotEnoughItems},
		{name: "the tax over the budget", adena: 100000, tax: 5000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newShadowBrain(t, adenaStack(tt.adena), shWornArtisan)
			shadowVisit(t, b)
			shadowStep(t, b, at(time.Second), actBypass, nil)
			b.handleOne(t, shadowBandPage, at(2*time.Second))
			shadowStep(t, b, at(2*time.Second), actBypass, nil)
			b.handleOne(t, shadowList(tt.tax), at(3*time.Second))
			end := at(3 * time.Second)
			if tt.msg != 0 {
				shadowStep(t, b, end, actMultiSellChoose, nil)
				b.handleOne(t, SystemMessage{ID: tt.msg}, at(3500*time.Millisecond))
				end = at(4 * time.Second)
			}
			if a, ok := b.ruleShadow(end); ok || b.shadow.v.active() {
				t.Fatalf("ruleShadow = %d %v, visit %+v, want it over", a.kind, ok, b.shadow.v)
			}
			if !b.shadow.shunned.held(shadowNPC, end) || !b.shadow.restUntil.Equal(end.Add(shadowRest)) || b.startShadow(end.Add(time.Minute)) {
				t.Fatalf("merchant shunned %v, rest until %v, want both", b.shadow.shunned.held(shadowNPC, end), b.shadow.restUntil)
			}
		})
	}
}

// TestShadowExpiry checks the fall back: with the shadow sword worn, the
// D sword it replaced is kept (not junk) and a lesser one is junk; once
// the server destroys the shadow sword the gear errand wears the kept one,
// or the renewal carried for it, never the kept one over the renewal.
func TestShadowExpiry(t *testing.T) {
	tests := []struct {
		name  string
		items []Item
		want  int32
	}{
		{name: "the kept sword", items: []Item{wornShadow(1), shKeptArtisan, shCarriedLong}, want: shKeptArtisan.ObjectID},
		{name: "the renewal", items: []Item{wornShadow(1), shKeptArtisan, shCarriedLong, spareShadow()}, want: 302},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newShadowBrain(t, tt.items...)
			if a, ok := b.ruleGear(t0); ok {
				t.Fatalf("ruleGear = %d % x while the shadow sword lasts, want nothing", a.kind, a.payload)
			}
			j := b.junk()
			if _, ok := j[shCarriedLong.ObjectID]; !ok || len(j) != 1 {
				t.Fatalf("junk = %v, want the long sword only", j)
			}
			b.handleOne(t, InventoryUpdate{Changes: []ItemChange{{State: ItemRemoved, Item: wornShadow(0)}}}, at(time.Minute))
			a, ok := b.ruleGear(at(time.Minute))
			if !ok || !bytes.Equal(a.payload, botwire.EncodeUseItem(tt.want)) {
				t.Fatalf("ruleGear = %d %v % x, want object %d worn", a.kind, ok, a.payload, tt.want)
			}
		})
	}
}

// TestShadowPermanentUpgrade checks a permanent weapon carried while the
// shadow sword is worn: one beating only the kept sword waits for the
// expiry, kept as an upgrade; one beating the shadow sword too goes on.
func TestShadowPermanentUpgrade(t *testing.T) {
	b := newShadowBrain(t, wornShadow(250), shKeptArtisan, shCarriedC)
	if a, ok := b.ruleGear(t0); ok {
		t.Fatalf("ruleGear = %d % x, want the C sword to wait", a.kind, a.payload)
	}
	j := b.junk()
	if _, ok := j[shCarriedC.ObjectID]; ok {
		t.Fatal("the C sword waiting for the expiry is junk")
	}
	if _, ok := j[shKeptArtisan.ObjectID]; !ok {
		t.Fatal("the D sword the C sword replaces is not junk")
	}
	b = newShadowBrain(t, wornShadow(250), shKeptArtisan, shCarriedGreat)
	if a, ok := b.ruleGear(t0); !ok || !bytes.Equal(a.payload, botwire.EncodeUseItem(shCarriedGreat.ObjectID)) {
		t.Fatalf("ruleGear = %d %v % x, want the great C sword over the shadow one", a.kind, ok, a.payload)
	}
}

// TestShadowManaLeft checks the mana the bot counts on: the ManaLeft
// reported, less the minutes worn since its report on the injected clock;
// an unworn one keeps its mana.
func TestShadowManaLeft(t *testing.T) {
	b := newShadowBrain(t)
	b.handleOne(t, ItemList{Items: []Item{wornShadow(300), spareShadow()}}, t0)
	worn, spare := b.world.Inventory.Items[shadowWornObj], b.world.Inventory.Items[302]
	if got := b.manaLeft(worn, at(100*time.Minute+30*time.Second)); got != 200 {
		t.Errorf("worn mana = %d, want 200", got)
	}
	if got := b.manaLeft(spare, at(100*time.Minute)); got != 300 {
		t.Errorf("spare mana = %d, want 300", got)
	}
	if got := b.manaLeft(worn, at(400*time.Minute)); got != 0 {
		t.Errorf("mana past its end = %d, want 0", got)
	}
	b.handleOne(t, InventoryUpdate{Changes: []ItemChange{{State: ItemModified, Item: wornShadow(150)}}}, at(200*time.Minute))
	if got := b.manaLeft(b.world.Inventory.Items[shadowWornObj], at(230*time.Minute)); got != 120 {
		t.Errorf("mana after a report = %d, want 120", got)
	}
	w := b.worn()
	if b.renews(&w, at(229*time.Minute)) || !b.renews(&w, at(231*time.Minute)) {
		t.Error("renewal not due exactly under ShadowRenew minutes left")
	}
}

// TestShadowNeverCrystallized checks that a shadow weapon is never worth
// crystallizing, whatever its crystals are worth.
func TestShadowNeverCrystallized(t *testing.T) {
	m := &TravelMap{
		crystals: map[int32]crystalYield{shadowSword: {crystal: 1459, count: 100, grade: 2}, cSword: {crystal: 1459, count: 100, grade: 2}},
		prices:   map[int32]int32{shadowSword: 1, cSword: 1, 1459: 100},
		shadows:  map[int32]bool{shadowSword: true},
	}
	if _, ok := m.worthCrystallizing(shadowSword, 2); ok {
		t.Error("a shadow weapon worth crystallizing")
	}
	if _, ok := m.worthCrystallizing(cSword, 2); !ok {
		t.Error("the permanent C sword not worth crystallizing")
	}
}

// TestShadowInspection checks the panel's line: the worn shadow weapon,
// its mana left, the weapon kept and the renewal.
func TestShadowInspection(t *testing.T) {
	b := newShadowBrain(t)
	b.handleOne(t, ItemList{Items: []Item{wornShadow(150), shKeptArtisan}}, t0)
	got, ok := b.shadowInspection(at(40 * time.Minute))
	if want := (ShadowInspection{TemplateID: shadowSword, ManaLeft: 110, Kept: artisansSword, Renews: true}); !ok || got != want {
		t.Fatalf("shadowInspection = %+v %v, want %+v", got, ok, want)
	}
	b = newShadowBrain(t, shWornArtisan)
	if _, ok := b.shadowInspection(t0); ok {
		t.Fatal("a rental inspected with no shadow weapon worn")
	}
}
