package workshop

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestHold: the keep hook keeps a target's material, every recipe scroll (one it cannot register
// too: stock to sell), a target's product and Crystal D and C no target takes (products to list,
// never junk), and releases a material no target needs.
func TestHold(t *testing.T) {
	r := newRig(t)
	for _, tt := range []struct {
		name string
		item int32
		want bool
	}{
		{"target material", wsOre, true},
		{"unregistrable scroll", wsShieldScroll, true},
		{"target product", wsSword, true},
		{"Crystal C no target takes", botclient.CrystalC, true},
		{"Crystal D no target takes", botclient.CrystalD, true},
		{"material of a recipe not in the book", wsStone, false},
	} {
		if got := r.cfg.Persona.Holds(r.w, Item{ObjectID: 1, TemplateID: tt.item, Count: 1}).Keep; got != tt.want {
			t.Errorf("%s: keep = %v, want %v", tt.name, got, tt.want)
		}
	}
	if k := r.ws.keepSets(t0); k.materials[botclient.CrystalC] {
		t.Fatal("fixture: a target's chain takes Crystal C, want none")
	}
	r.w.Recipes.Dwarven = []int32{wsHelmRcp}
	if r.cfg.Persona.Holds(r.w, Item{ObjectID: 1, TemplateID: wsOre, Count: 1}).Keep {
		t.Error("ore kept with the sword recipe gone from the book, want it released")
	}
}

// TestWireWraps: Wire wraps the persona's own keep hook once, after it: the persona's answer
// stands, the workshop's adds its keeps and its no-wear marks; the persona is the brain's own
// copy, so a new workshop on a fresh persona wraps once again and the old wrap never stacks.
func TestWireWraps(t *testing.T) {
	calls := 0
	own := func(_ *botclient.World, it Item) Hold {
		calls++
		return Hold{Keep: it.TemplateID == wsStone, NoWear: it.TemplateID == wsGem}
	}
	r := newRigWith(t, nil)
	// A second brain: its persona is a fresh copy carrying the persona's own hook.
	p := botclient.WorkshopPersona()
	p.Workshop, p.Holds = spells(0, 0), own
	p.Workshop.TownMin, p.Workshop.TownMax = 1, 1
	cfg := *r.cfg
	cfg.Persona = p
	for i := range 2 {
		ws := New(Deps{World: r.w, Persona: &cfg.Persona, Cfg: &cfg})
		ws.Wire()
		before := calls
		h := cfg.Persona.Holds(r.w, Item{ObjectID: 5, TemplateID: wsStone})
		if !h.Keep || calls-before != 1 {
			t.Fatalf("wrap %d: the persona's keep = %v after %d calls of its own hook, want kept and one call", i, h.Keep, calls-before)
		}
		cfg.Persona.Holds = own // the next session's persona is a fresh copy
	}
	ws := New(Deps{World: r.w, Persona: &cfg.Persona, Cfg: &cfg})
	ws.Wire()
	ws.MarkBought(77)
	if h := cfg.Persona.Holds(r.w, Item{ObjectID: 77, TemplateID: wsSword}); !h.NoWear {
		t.Error("a piece bought to crystallize is worn, want the no-wear mark")
	}
	if h := cfg.Persona.Holds(r.w, Item{ObjectID: 78, TemplateID: wsGem}); !h.NoWear {
		t.Error("the persona's own no-wear mark is lost")
	}
}

// TestStockRequest checks the town spell's stock request: withdraw what the best covered chains
// take, keep one unit of every base material carried, deposit the rest of the keep hook's
// materials.
func TestStockRequest(t *testing.T) {
	tests := []struct {
		name         string
		carried      []Item
		stored       []botclient.WarehouseItem
		wantWithdraw []Row
		wantDeposit  []Row
	}{
		{
			name:         "chain covered by the warehouse",
			stored:       []botclient.WarehouseItem{{ObjectID: 700, TemplateID: wsOre, Count: 5}},
			wantWithdraw: []Row{{TemplateID: wsOre, Count: 2}},
		},
		{
			name:         "chain short: one unit to list",
			stored:       []botclient.WarehouseItem{{ObjectID: 700, TemplateID: wsOre, Count: 1}, {ObjectID: 701, TemplateID: wsGem, Count: 2}},
			wantWithdraw: []Row{{TemplateID: wsOre, Count: 1}, {TemplateID: wsGem, Count: 1}},
		},
		{
			name:        "carried past the chain's take",
			carried:     []Item{stack(200, wsOre, 7)},
			wantDeposit: []Row{{TemplateID: wsOre, Count: 5}},
		},
		{
			name:        "short chain's material: one unit kept",
			carried:     []Item{stack(201, wsGem, 2), stack(202, wsStone, 4), stack(203, wsShieldScroll, 1)},
			wantDeposit: []Row{{TemplateID: wsGem, Count: 1}},
		},
		{name: "nothing to stock"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.carried...)
			r.wh.private = botclient.WarehouseStatus{Known: true, Contents: tt.stored}
			got := r.ws.stockRequest(t0)
			if !slices.Equal(got.Withdraw, tt.wantWithdraw) || !slices.Equal(got.Deposit, tt.wantDeposit) {
				t.Fatalf("stock = withdraw %v deposit %v, want withdraw %v deposit %v", got.Withdraw, got.Deposit, tt.wantWithdraw, tt.wantDeposit)
			}
		})
	}
}

// TestStockShared: two picked crafts never count the same material. Three learned crafts take 2 ore
// each and the warehouse holds 2: the first takes them, the next two are short, and the helm (3
// gem) is the spell's second craft, its gems withdrawn in full.
func TestStockShared(t *testing.T) {
	const (
		axe, bow           int32 = 9104, 9105
		axeRcp, bowRcp     int32 = 9124, 9125
		axeScroll, bowScrl int32 = 9134, 9135
	)
	r := newRigWith(t, func(dp *datapack.Datapack) {
		recipes := maps.Clone(dp.Recipes)
		recipes[axeRcp] = datapack.Recipe{
			ID: axeRcp, ScrollID: axeScroll, Level: 1, SuccessRate: 100, Dwarven: true,
			Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: axe, Count: 1},
		}
		recipes[bowRcp] = datapack.Recipe{
			ID: bowRcp, ScrollID: bowScrl, Level: 1, SuccessRate: 100, Dwarven: true,
			Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: bow, Count: 1},
		}
		dp.Recipes = recipes
		dp.Items[axe] = datapack.Item{ID: axe, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 4500}
		dp.Items[bow] = datapack.Item{ID: bow, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 4000}
		dp.Prices[axe], dp.Prices[bow] = 4500, 4000
	})
	r.w.Recipes.Dwarven = []int32{wsSwordRcp, wsHelmRcp, axeRcp, bowRcp}
	r.wh.private = botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{{ObjectID: 700, TemplateID: wsOre, Count: 2}, {ObjectID: 701, TemplateID: wsGem, Count: 3}}}
	got := r.ws.stockRequest(t0)
	want := []Row{{TemplateID: wsOre, Count: 2}, {TemplateID: wsGem, Count: 3}}
	if !slices.Equal(got.Withdraw, want) || len(got.Deposit) != 0 {
		t.Fatalf("stock = withdraw %v deposit %v, want withdraw %v", got.Withdraw, got.Deposit, want)
	}
}

// TestLearn: the workshop hands rule "recipe" a carried scroll of a recipe it can register; none out
// of its Create Item's reach, already in the book, with its page full (ExStorageMaxCount), or
// refused this session.
func TestLearn(t *testing.T) {
	scroll := func(id int32) Item { return stack(300+id%100, id, 1) }
	refusal := func(msg int32) botclient.LearnResult {
		return botclient.LearnResult{Scroll: wsHelmScroll, Outcome: botclient.LearnRefused, Msg: msg}
	}
	tests := []struct {
		name  string
		items []Item
		book  []int32
		room  int32
		last  botclient.LearnResult
		want  int32
	}{
		{name: "registrable", items: []Item{scroll(wsHelmScroll)}, book: []int32{wsSwordRcp}, want: wsHelmScroll},
		{name: "above Create Item", items: []Item{scroll(wsShieldScroll)}, book: []int32{wsSwordRcp}},
		{name: "already known", items: []Item{scroll(wsSwordScroll)}, book: []int32{wsSwordRcp}},
		{name: "page full", items: []Item{scroll(wsHelmScroll)}, book: []int32{wsSwordRcp}, room: 1},
		{name: "room left", items: []Item{scroll(wsHelmScroll)}, book: []int32{wsSwordRcp}, room: 2, want: wsHelmScroll},
		{name: "refused", items: []Item{scroll(wsHelmScroll)}, book: []int32{wsSwordRcp}, last: refusal(404)},
		{name: "refused, already registered", items: []Item{scroll(wsHelmScroll)}, book: []int32{wsSwordRcp}, last: refusal(840)},
		{name: "refused, no ability", items: []Item{scroll(wsHelmScroll)}, book: []int32{wsSwordRcp}, last: refusal(1061)},
		{name: "refused, page full", items: []Item{scroll(wsHelmScroll)}, book: []int32{wsSwordRcp}, last: refusal(894)},
		{name: "store open, retried", items: []Item{scroll(wsHelmScroll)}, book: []int32{wsSwordRcp}, last: refusal(1067), want: wsHelmScroll},
		{name: "casting, retried", items: []Item{scroll(wsHelmScroll)}, book: []int32{wsSwordRcp}, last: refusal(1068), want: wsHelmScroll},
		{
			name: "a refusal of another outcome", items: []Item{scroll(wsHelmScroll)}, book: []int32{wsSwordRcp},
			last: botclient.LearnResult{Scroll: wsHelmScroll, Msg: 404}, want: wsHelmScroll,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.items...)
			r.w.Recipes.Dwarven = tt.book
			r.w.Self.StorageLimits.DwarfRecipe = tt.room
			if got := r.ws.Learn(tt.last); got != tt.want {
				t.Fatalf("Learn = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestBuysScroll: the workshop buys a scroll it neither carries nor had refused, whose recipe is
// learnable now or at the next craft level; the shield's (level 5) is out of reach.
func TestBuysScroll(t *testing.T) {
	tests := []struct {
		name    string
		carried []Item
		refused bool
		book    []int32
		scroll  int32
		want    bool
	}{
		{name: "learnable", book: []int32{wsSwordRcp}, scroll: wsHelmScroll, want: true},
		{name: "carried", carried: []Item{stack(1, wsHelmScroll, 1)}, book: []int32{wsSwordRcp}, scroll: wsHelmScroll},
		{name: "refused", refused: true, book: []int32{wsSwordRcp}, scroll: wsHelmScroll},
		{name: "in the book", book: []int32{wsSwordRcp, wsHelmRcp}, scroll: wsHelmScroll},
		{name: "out of reach", book: []int32{wsSwordRcp}, scroll: wsShieldScroll},
		{name: "no recipe teaches it", book: []int32{wsSwordRcp}, scroll: wsStone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.carried...)
			r.w.Recipes.Dwarven = tt.book
			if tt.refused {
				r.ws.refused = map[int32]bool{tt.scroll: true}
			}
			if got := r.ws.BuysScroll(tt.scroll); got != tt.want {
				t.Fatalf("BuysScroll = %v, want %v", got, tt.want)
			}
		})
	}
	// One craft level up counts: the shield's recipe is level 5, Create Item 4 reaches it.
	r := newRig(t)
	r.w.Skills[skillCreateItem] = botclient.KnownSkill{ID: skillCreateItem, Level: 4}
	if !r.ws.BuysScroll(wsShieldScroll) || r.ws.Learnable(wsShieldRcp) {
		t.Error("a scroll one level up is bought now and registered later")
	}
}

// dGear is the fixture with the sword D-grade gear whose crystals are worth more than it, the
// Crystallize skill at level 1, and the products kept for ProductAge.
func dGear(dp *datapack.Datapack) {
	it := dp.Items[wsSword]
	it.Grade, it.CrystalCount = 1, 100
	dp.Items[wsSword] = it
	dp.Prices[botclient.CrystalD] = 650
}

// TestCrystalGear: a looted D-grade piece the workshop keeps to crystallize is kept by the hook
// (crystalLoot) and unwanted once nothing else keeps it; a product it crafted is its own (kept as
// a product) until aged, a customer asking for it on the board keeps it too, and the gear errand
// wearing it next saves it.
func TestCrystalGear(t *testing.T) {
	r := newRigWith(t, dGear)
	r.w.Skills[248] = botclient.KnownSkill{ID: 248, Level: 1}
	r.cfg.Persona.Workshop.ProductAge = 0
	sword := Item{ObjectID: 40, TemplateID: wsSword, Count: 1}
	if !r.ws.crystalLoot(sword) || !r.ws.crystalWorth(sword) {
		t.Fatal("fixture: the D-grade sword is not worth crystallizing")
	}
	if r.ws.unwantedGear(sword) {
		t.Error("the sword is a learned target's product: unwanted, want kept as a product")
	}
	r.ws.MarkBought(40)
	if !r.ws.unwantedGear(sword) {
		t.Error("a piece bought to crystallize is kept as a product, want it unwanted")
	}
	r.w.Recipes.Dwarven = []int32{wsHelmRcp}
	r.ws.planned = false
	if !r.ws.unwantedGear(Item{ObjectID: 41, TemplateID: wsSword, Count: 1}) {
		t.Error("a looted sword no target makes is kept, want it unwanted")
	}
	if r.ws.unwantedGear(Item{ObjectID: 42, TemplateID: wsStone, Count: 1}) {
		t.Error("a stone is crystallized")
	}
}

// TestStampProducts: the first stamp notes a carried D-grade product; ProductAge later it is aged
// and released to crystallize; ProductAge 0 ages none; an object no longer carried leaves the
// notes, a bought piece no longer carried its mark.
func TestStampProducts(t *testing.T) {
	r := newRigWith(t, dGear, stack(40, wsSword, 1), stack(41, wsGem, 1))
	r.w.Skills[248] = botclient.KnownSkill{ID: 248, Level: 1}
	r.cfg.Persona.Workshop.ProductAge = time.Hour
	sword := Item{ObjectID: 40, TemplateID: wsSword, Count: 1}
	r.ws.StampProducts(t0)
	if r.ws.Aged(40) || r.ws.Aged(41) {
		t.Fatal("aged at the first stamp")
	}
	r.ws.StampProducts(at(time.Hour - time.Second))
	if r.ws.Aged(40) {
		t.Fatal("aged a second before ProductAge")
	}
	if !r.cfg.Persona.Holds(r.w, sword).Keep {
		t.Fatal("the product is released before it aged")
	}
	r.ws.StampProducts(at(time.Hour))
	if !r.ws.Aged(40) || r.ws.Aged(41) {
		t.Fatalf("aged: sword %v gem %v, want the product alone", r.ws.Aged(40), r.ws.Aged(41))
	}
	if !r.cr.Released(sword) || !r.ws.unwantedGear(sword) {
		t.Error("an aged product is not released to crystallize")
	}
	r.cfg.Persona.Workshop.ProductAge = 0
	r.ws.productSeen = nil
	r.ws.StampProducts(at(5 * time.Hour))
	if r.ws.Aged(40) {
		t.Error("ProductAge 0 aged a product")
	}
	r.ws.MarkBought(90)
	r.ws.StampProducts(at(6 * time.Hour))
	if r.ws.Bought(90) {
		t.Error("a bought mark outlived its object")
	}
}

// TestUnwantedGearWornNext: a looted piece no target makes, which the gear errand wears next, is
// never crystallized; without that errand it is unwanted.
func TestUnwantedGearWornNext(t *testing.T) {
	r := newRigWith(t, func(dp *datapack.Datapack) {
		dGear(dp)
		it := dp.Items[wsSword]
		it.Stats = datapack.Stats{PAtk: 50}
		dp.Items[wsSword] = it
	})
	r.w.Skills[248] = botclient.KnownSkill{ID: 248, Level: 1}
	r.w.Skills[botclient.ExpertiseSkill] = botclient.KnownSkill{ID: botclient.ExpertiseSkill, Level: 1}
	r.cfg.Persona.Gear = botclient.GearPolicy{Equip: true, MaxGrade: 5}
	gi, ok := r.cfg.Travel.Gear()[wsSword]
	if !ok {
		t.Fatal("fixture: the sword is no gear")
	}
	sword := Item{ObjectID: 40, TemplateID: wsSword, Count: 1, BodySlot: gi.Part()}
	r.w.Apply(botclient.ItemList{Items: []Item{sword}}, t0)
	r.w.Recipes.Dwarven = []int32{wsHelmRcp}
	if !r.ws.unwantedGear(sword) {
		t.Fatal("fixture: a looted sword no target makes, with no gear errand, is kept")
	}
	r.ws.d.Gear = gear.New(gear.Deps{
		World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg,
		Build: func() facts.Build {
			return facts.Build{Build: botclient.Build{Kit: botclient.ClassKit{Gear: botclient.GearClass{Weapons: []string{"SWORD"}}}}}
		},
	})
	if !r.ws.d.Gear.WearsNext(sword) {
		t.Fatal("fixture: the gear errand does not wear the sword next")
	}
	if r.ws.unwantedGear(sword) {
		t.Error("the sword the gear errand wears next is unwanted")
	}
}
