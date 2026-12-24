package crafting

import (
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/fatal10110/acis_golang/shared/data/xml"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The D-grade gear a spawned merchant sells in the crystal supply tests (#981), at the
// datapack's 650 adena a Crystal D: boots and gloves of 38 crystals, gaiters of 340, and a piece
// cheaper per crystal that the setups add.
const (
	csBoots   int32 = 9301
	csGloves  int32 = 9302
	csGaiters int32 = 9303
	csCheap   int32 = 9305
	csVendor  int32 = 30001
	csSmith   int32 = 30526
	// The Crystal C batch: the artisan's sword a merchant sells, and the C dual list 1001 makes
	// of two of them and Crystal D.
	csArtisan int32 = 2000
	csDualC   int32 = 2561
)

// csData is the datapack of the supply tests: a merchant selling the D gear and the artisan's
// sword, a blacksmith whose list 1001 makes the C dual from two swords and 54 Crystal D, both
// spawned, over the html pages the travel map walks to index the list.
func csData(t testing.TB, withCheap bool) func(dp *datapack.Datapack) {
	html, _, err := xml.LoadHTMLFS(fs.FS(fstest.MapFS{
		"merchant/30001.htm":  {Data: []byte(`<a action="bypass -h npc_%objectId%_Buy 1">Buy</a>`)},
		"default/30526.htm":   {Data: []byte(`<a action="bypass -h npc_%objectId%_Link common/duals_01.htm">Duals</a>`)},
		"common/duals_01.htm": {Data: []byte(`<a action="bypass -h npc_%objectId%_multisell 1001">Exchange</a>`)},
	}))
	if err != nil {
		t.Fatal(err)
	}
	return func(dp *datapack.Datapack) {
		czData(dp)
		gear := []struct {
			id           int32
			count, price int32
			ref          int32
		}{{csBoots, 38, 22990, 15000}, {csGloves, 38, 22990, 15000}, {csGaiters, 340, 205700, 137000}}
		if withCheap {
			gear = append(gear, struct {
				id           int32
				count, price int32
				ref          int32
			}{csCheap, 1000, 600000, 400000})
		}
		var products []datapack.Product
		for _, g := range gear {
			dp.Items[g.id] = datapack.Item{ID: g.id, Type: "Armor", Grade: 1, CrystalCount: g.count, Price: g.ref}
			dp.Prices[g.id] = g.ref
			products = append(products, datapack.Product{ItemID: g.id, Price: g.price})
		}
		dp.Items[csArtisan] = datapack.Item{ID: csArtisan, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Grade: 1, Price: 700000, Stats: datapack.Stats{PAtk: 50}, CrystalCount: 100}
		dp.Items[csDualC] = datapack.Item{
			ID: csDualC, Type: "Weapon", BodyPart: "lrhand", Kind: botclient.KindDual, Grade: 2, Price: 2000000,
			Stats: datapack.Stats{PAtk: 100}, CrystalCount: 784,
		}
		dp.Prices[csArtisan], dp.Prices[csDualC] = 700000, 2000000
		products = append(products, datapack.Product{ItemID: csArtisan, Price: 644000})
		dp.HTML = html
		dp.Spawnlist = &datapack.Spawnlist{Makers: []*datapack.Maker{{Spawns: []datapack.Spawn{
			{NPCID: csVendor, Positions: []datapack.Position{{X: 1000}}},
			{NPCID: csSmith, Positions: []datapack.Position{{X: 3000}}},
		}}}}
		dp.NPCs = map[int32]datapack.NPC{csVendor: {Type: "Merchant"}, csSmith: {Type: "Folk"}}
		dp.BuyLists = []datapack.BuyList{{ID: 1, NPCID: csVendor, Products: products}}
		dp.Multisells = []datapack.Multisell{{
			Name: botclient.DualList, NPCs: []int32{csSmith},
			Rows: []datapack.MultisellRow{{
				Ingredients: []datapack.MultisellItem{
					{ItemID: csArtisan, Count: 1},
					{ItemID: csArtisan, Count: 1},
					{ItemID: botclient.CrystalD, Count: 54},
					{ItemID: adenaItem, Count: 94250, TaxIngredient: true},
				},
				Products: []datapack.MultisellItem{{ItemID: csDualC, Count: 1}},
			}},
		}}
	}
}

const adenaItem int32 = 57

// workshopRig is a rig whose workshop is on: its keep sets need need Crystal D and cNeed Crystal C
// a craft, it keeps everything it loots to crystallize, and it holds what the rig carries.
func workshopRig(t testing.TB, level int32, withCheap bool, need, cNeed int64, items ...Item) *rig {
	t.Helper()
	r := newRigWith(t, rigOpts{dp: csData(t, withCheap)}, items...)
	r.w.Skills[skillCrystallize] = botclient.KnownSkill{ID: skillCrystallize, Level: level}
	h := &r.c.Hooks().Workshop
	h.On = func() bool { return true }
	h.Keep = func() WorkshopKeep {
		return WorkshopKeep{Crystals: map[int32]int64{botclient.CrystalD: need, botclient.CrystalC: cNeed}}
	}
	h.Loot = func(Item) bool { return true }
	h.Worth = func(Item) bool { return true }
	h.Unwanted = func(Item) bool { return true }
	h.Aged = func(int32) bool { return false }
	return r
}

func stackOf(obj, id, n int32) Item { return Item{ObjectID: obj, TemplateID: id, Count: n} }

// TestCrystalGearWants (#981): while the workshop's chains lack Crystal D (carried, stored, and
// what the gear it holds to crystallize gives), its shop errand's workshop tier buys the D-grade
// gear spawned merchants sell cheapest per crystal, the smallest of equal ones, as many pieces as
// the lack takes, within the adena past the tier's floor; holding the Crystal D, or no
// Crystallize, buys none.
func TestCrystalGearWants(t *testing.T) {
	tests := []struct {
		name   string
		level  int32
		cheap  bool
		need   int64
		items  []Item
		stored []WhItem
		budget int64
		noLoot int32
		want   []botwire.BuyRow
	}{
		{name: "no Crystal D", level: 1, need: 2, want: []botwire.BuyRow{{Item: csBoots, Count: 1}}},
		{name: "one Crystal D short", level: 1, need: 2, items: []Item{stackOf(900, botclient.CrystalD, 1)}, want: []botwire.BuyRow{{Item: csBoots, Count: 1}}},
		{name: "Crystal D carried", level: 1, need: 2, items: []Item{stackOf(900, botclient.CrystalD, 2)}},
		{name: "Crystal D stored", level: 1, need: 2, stored: []WhItem{{ObjectID: 700, TemplateID: botclient.CrystalD, Count: 2}}},
		{name: "boots carried to crystallize", level: 1, need: 2, items: []Item{stackOf(950, csBoots, 1)}},
		{name: "boots stored to crystallize", level: 1, need: 2, stored: []WhItem{{ObjectID: 701, TemplateID: csBoots, Count: 1}}},
		{name: "no Crystallize", level: 0, need: 2},
		{name: "no chain takes any", level: 1},
		{name: "cheaper per crystal", level: 1, cheap: true, need: 2, want: []botwire.BuyRow{{Item: csCheap, Count: 1}}},
		{name: "cheaper per crystal past the budget", level: 1, cheap: true, need: 2, budget: 300000, want: []botwire.BuyRow{{Item: csBoots, Count: 1}}},
		{name: "no piece within the budget", level: 1, need: 2, budget: 19000},
		{name: "a customer asks for the boots", level: 1, need: 2, noLoot: csBoots, want: []botwire.BuyRow{{Item: csGloves, Count: 1}}},
		{name: "a large lack rounds up", level: 1, need: 40, want: []botwire.BuyRow{{Item: csBoots, Count: 2}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := workshopRig(t, tt.level, tt.cheap, tt.need, 0, append([]Item{adena(1_000_000)}, tt.items...)...)
			r.status.Known = true
			r.c.d.Private = func() Status { return Status{Known: true, Contents: tt.stored} }
			// The budget is the adena past the floor.
			r.c.d.Floor = func() int64 { return 0 }
			if tt.budget > 0 {
				r.c.d.Floor = func() int64 { return 1_000_000 - tt.budget }
			}
			if tt.noLoot != 0 {
				r.c.Hooks().Workshop.Loot = func(it Item) bool { return it.TemplateID != tt.noLoot }
			}
			got := r.c.CrystalGearWants()
			if !slices.Equal(got, tt.want) {
				t.Fatalf("CrystalGearWants = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestCrystalSupplyOff: with the workshop's hooks off, or the persona's shop gone, nothing of the
// supply answers: it is the bot of a persona with no workshop.
func TestCrystalSupplyOff(t *testing.T) {
	r := czRig(t, 2, adena(1_000_000), stackOf(950, csBoots, 1))
	c := r.c
	if got := c.CrystalGearWants(); got != nil {
		t.Errorf("CrystalGearWants = %v with no workshop", got)
	}
	if o, ok := c.CrystalExchange(); ok {
		t.Errorf("CrystalExchange = %+v with no workshop", o)
	}
	if c.CrystalDShort() || c.GearWork(1<<40) || c.BuyGear(czWeapon, 1) || c.BatchGear(czWeapon) || c.Released(gotWeapon) {
		t.Error("the supply answers with no workshop")
	}
	if (*Crafting)(nil).DGear(czWeapon) {
		t.Error("DGear answers on a nil Crafting")
	}
	c.NoteBuy([]botwire.BuyRow{{Item: csBoots, Count: 1}})
	c.NoteShopGear()
	if c.shopGear.items != nil {
		t.Errorf("the shop note %+v with no workshop", c.shopGear)
	}
}

// TestCrystalBuyGear holds the buy store's test of a piece of D-grade gear: worth crystallizing,
// kept to crystallize, listable, at a price over the merchant's buy-back and under its crystals'
// worth, while the Crystal D is short.
func TestCrystalBuyGear(t *testing.T) {
	r := workshopRig(t, 1, false, 2, 0, adena(1_000_000), stackOf(950, csBoots, 1))
	r.cfg.Persona.Workshop.BuyMarkupMax = 80
	h := &r.c.Hooks().Workshop
	h.BuyListable = func(int32) bool { return true }
	// Boots: 15000 by reference, 38 crystals of 650 are worth 24700.
	for _, tt := range []struct {
		name  string
		t     int32
		price int32
		want  bool
	}{
		{"within", csBoots, 20000, true},
		{"under the buy-back", csBoots, 1, false},
		{"over the crystals' worth", csBoots, 24700, false},
		{"not D-grade gear", steel, 100, false},
	} {
		if got := r.c.BuyGear(tt.t, tt.price); got != tt.want {
			t.Errorf("%s: BuyGear(%d, %d) = %v, want %v", tt.name, tt.t, tt.price, got, tt.want)
		}
	}
	h.BuyListable = func(int32) bool { return false }
	if r.c.BuyGear(csBoots, 20000) {
		t.Error("BuyGear lists a piece the store cannot list")
	}
	h.BuyListable = func(int32) bool { return true }
	if !r.c.GearWork(1_000_000) {
		t.Error("GearWork: the boots carried are work for the buy store")
	}
	if r.c.GearWork(1) {
		t.Error("GearWork: a budget of 1 adena covers no piece")
	}
	r.w.Skills[skillCrystallize] = botclient.KnownSkill{ID: skillCrystallize, Level: 1}
	r.c.d.Private = func() Status {
		return Status{Known: true, Contents: []WhItem{{ObjectID: 1, TemplateID: botclient.CrystalD, Count: 2}}}
	}
	if r.c.CrystalDShort() || r.c.GearWork(1_000_000) {
		t.Error("the Crystal D is short with two stored")
	}
}

// TestCrystalShopGear: the pieces the shop errand's gear purchase brought are marked bought, and
// the note ends once it marked some; a piece the bot carried before is none of them.
func TestCrystalShopGear(t *testing.T) {
	r := workshopRig(t, 1, false, 100, 0, adena(1_000_000), stackOf(950, csBoots, 1))
	var bought []int32
	r.c.Hooks().Workshop.MarkBought = func(id int32) { bought = append(bought, id) }
	r.c.NoteBuy([]botwire.BuyRow{{Item: csBoots, Count: 1}, {Item: czWeapon, Count: 1}})
	r.feed(t0, botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemAdded, Item: stackOf(951, csBoots, 1)}, {State: botclient.ItemAdded, Item: stackOf(952, czWeapon, 1)},
	}})
	r.c.NoteShopGear()
	if !slices.Equal(bought, []int32{951}) {
		t.Fatalf("marked bought %v, want the new boots only: the weapon was no row of the supply and the old boots were carried", bought)
	}
	r.c.NoteShopGear()
	if len(bought) != 1 {
		t.Fatalf("marked bought %v after the note ended", bought)
	}
}

// TestCrystalReleased: a D-grade product the sell store aged, or a piece bought to crystallize, is
// released to the craft step while no customer asks for it.
func TestCrystalReleased(t *testing.T) {
	r := workshopRig(t, 1, false, 2, 0, adena(1000))
	h := &r.c.Hooks().Workshop
	h.Bought = func(id int32) bool { return id == 951 }
	h.Aged = func(id int32) bool { return id == 952 }
	for _, tt := range []struct {
		it   Item
		want bool
	}{
		{stackOf(951, csBoots, 1), true}, {stackOf(952, csBoots, 1), true}, {stackOf(953, csBoots, 1), false}, {stackOf(951, steel, 1), false},
	} {
		if got := r.c.Released(tt.it); got != tt.want {
			t.Errorf("Released(%+v) = %v, want %v", tt.it, got, tt.want)
		}
	}
	h.Loot = func(Item) bool { return false }
	if r.c.Released(stackOf(951, csBoots, 1)) {
		t.Error("released a piece a customer asks for")
	}
}

// TestCrystalExchange (#982): short of Crystal C, a Warsmith's workshop plans the batch of list
// 1001: the C dual from two swords a spawned merchant sells and Crystal D, which it buys and
// trades, and only while the adena past the floor pays for it and the row is not refused.
func TestCrystalExchange(t *testing.T) {
	const swords = 2 * 644000
	newOffer := func(t *testing.T, level int32, mod func(r *rig)) (multisell.Offer, bool) {
		t.Helper()
		r := workshopRig(t, level, false, 0, 1000, adena(5_000_000))
		r.c.d.Private = func() Status { return Status{} }
		r.c.d.Floor = func() int64 { return 1000 }
		if mod != nil {
			mod(r)
		}
		return r.c.CrystalExchange()
	}
	o, ok := newOffer(t, 2, nil)
	if !ok || o.Item != csDualC || !o.Batch || !slices.Equal(o.Gear, []int32{csArtisan, csArtisan}) || o.Crystals != [2]int64{54, 0} ||
		!slices.Equal(o.Buy, []int32{csArtisan, csArtisan}) || o.Spend != swords || o.Cost != o.Spend {
		t.Fatalf("CrystalExchange = %+v %v, want the batch of two swords bought for %d (the tax ingredient's adena is none)", o, ok, swords)
	}
	for _, tt := range []struct {
		name  string
		level int32
		mod   func(r *rig)
	}{
		{"Crystallize 1 reaches no C", 1, nil},
		{"Crystal C held", 2, func(r *rig) {
			r.w.Apply(botclient.ItemList{Items: []Item{adena(5_000_000), stackOf(900, botclient.CrystalC, 1000)}}, t0)
		}},
		{"adena short", 2, func(r *rig) { r.c.d.Floor = func() int64 { return 5_000_000 } }},
		{"the row refused", 2, func(r *rig) {
			src := r.cfg.Travel.MultisellSources(csDualC)[0]
			r.c.d.Refused = func() map[botclient.MultisellSource]bool { return map[botclient.MultisellSource]bool{src: true} }
		}},
		{"the workshop off", 2, func(r *rig) { r.c.Hooks().Workshop.On = nil }},
	} {
		if o, ok := newOffer(t, tt.level, tt.mod); ok {
			t.Errorf("%s: CrystalExchange = %+v, want none", tt.name, o)
		}
	}
	// A sword carried unworn is not bought again.
	o, ok = newOffer(t, 2, func(r *rig) {
		r.w.Apply(botclient.ItemList{Items: []Item{adena(5_000_000), stackOf(900, csArtisan, 1)}}, t0)
	})
	if !ok || !slices.Equal(o.Buy, []int32{csArtisan}) || o.Spend != 644000 {
		t.Fatalf("with a sword carried: %+v %v, want one sword bought", o, ok)
	}
	// BatchGear: the planned batch's swords are never worn.
	r := workshopRig(t, 2, false, 0, 1000, adena(5_000_000))
	r.c.d.Planned = r.c.CrystalExchange
	if !r.c.BatchGear(csArtisan) || r.c.BatchGear(czWeapon) {
		t.Error("BatchGear: the batch's sword is held back, no other piece")
	}
}
