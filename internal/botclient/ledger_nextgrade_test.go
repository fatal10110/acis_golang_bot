package botclient

import (
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The next-grade fixture: a C-grade light set (two, the cheaper chosen), a
// C-grade heavy set, two C-grade swords, and a D-grade light set whose
// chest workshops crystallize.
const (
	ngCChest, ngCLegs, ngCHelm      int32 = 9601, 9602, 9603
	ngCGloves, ngCBoots, ngCShield  int32 = 9604, 9605, 9606
	ngCChest2, ngCHeavy, ngCHeavyLg int32 = 9611, 9621, 9622
	ngCSword, ngCSword2             int32 = 9631, 9632
	ngDChest, ngDLegs               int32 = 9641, 9642
	ngCGlovesRcp, ngCGlovesScroll   int32 = 9651, 9652
	ngNPC                           int32 = 20901
)

// nextGradeTravel is newGearBrain's travel map with the fixture's gear,
// sets, prices, drops and a recipe making the C gloves.
func nextGradeTravel(m *TravelMap) {
	piece := func(part int32, kind string, grade int32) gearItem {
		return gearItem{part: part, kind: kind, grade: grade}
	}
	maps.Copy(m.gear, map[int32]gearItem{
		ngCChest: piece(partChest, "LIGHT", 2), ngCLegs: piece(partLegs, "LIGHT", 2), ngCHelm: piece(partHead, "", 2),
		ngCGloves: piece(partGloves, "", 2), ngCBoots: piece(partFeet, "", 2), ngCShield: piece(partLHand, "", 2),
		ngCChest2: piece(partChest, "LIGHT", 2), ngCHeavy: piece(partChest, "HEAVY", 2), ngCHeavyLg: piece(partLegs, "HEAVY", 2),
		ngCSword: piece(partRHand, "SWORD", 2), ngCSword2: piece(partRHand, "SWORD", 2),
		ngDChest: piece(partChest, "LIGHT", 1), ngDLegs: piece(partLegs, "LIGHT", 1),
	})
	set := func(chest, legs, head, gloves, feet, shield int32) armorSet {
		var s armorSet
		s.pieces[slotBody], s.pieces[slotLegs], s.pieces[slotHead], s.pieces[slotGloves], s.pieces[slotFeet], s.pieces[slotShield] = chest, legs, head, gloves, feet, shield
		return s
	}
	m.sets = map[int32]armorSet{
		ngCChest:  set(ngCChest, ngCLegs, ngCHelm, ngCGloves, ngCBoots, ngCShield),
		ngCChest2: set(ngCChest2, ngCLegs, 0, 0, 0, 0),
		ngCHeavy:  set(ngCHeavy, ngCHeavyLg, 0, 0, 0, 0),
		ngDChest:  set(ngDChest, ngDLegs, 0, 0, 0, 0),
	}
	m.prices = map[int32]int32{
		ngCChest: 40000, ngCLegs: 25000, ngCHelm: 9000, ngCGloves: 6000, ngCShield: 8000, ngCChest2: 90000,
		ngCHeavy: 50000, ngCHeavyLg: 30000, ngCSword: 60000, ngCSword2: 95000, ngDChest: 7000, ngDLegs: 4000, crystalD: 600,
	}
	// The boots have no reference price: they are left out.
	m.drops = map[int32][]itemDrop{ngNPC: {
		{item: ngCChest, each: 0.01},
		{item: ngCLegs, each: 0.01},
		{item: ngCHelm, each: 0.01},
		{item: ngCBoots, each: 0.01},
		{item: ngCShield, each: 0.01, spoil: true},
		{item: ngCSword, each: 0.01},
		{item: ngCSword2, each: 0.01},
		{item: ngDChest, each: 0.02},
		{item: ngDLegs, each: 0.02},
	}}
	m.recipes = map[int32]datapack.Recipe{ngCGlovesRcp: {
		ID: ngCGlovesRcp, ScrollID: ngCGlovesScroll, Level: 5, SuccessRate: 100, Dwarven: true,
		Product: datapack.Ingredient{ItemID: ngCGloves, Count: 1},
	}}
}

// nextGradeCustomer is a fighter of class 0 (swords, light armor, a
// shield) at level, with Expertise at expertise, adena carried, on the
// fixture's travel map and market board r.
func nextGradeCustomer(t *testing.T, id, level, expertise, adena int32, setup func(*TravelMap) *StoreRegistry) *Brain {
	t.Helper()
	b := newGearBrain(t, expertise, adenaStack(adena))
	b.world.Self.ObjectID, b.world.Self.ClassID, b.world.Self.Level = id, classHumanFight, level
	b.persona.Gear.Classes = defaultGearClasses()
	b.persona.Market.MaxOverReference = 150
	b.cfg.Market = setup(b.cfg.Travel)
	return b
}

// TestLedgerNextGrade (DH3): a level 38 fighter (Expertise D) publishes the
// C-grade pieces of one light set and one sword whose source is a drop or
// a craft, at reference price, pays bounded by its adena past its floor;
// they reach the ledger. They sit in their own board field: the workshops'
// targets (workshopGear), the crystallize skip (crystalWorth), askedShot
// and the manufacture rows, which read the brains' demand, are unchanged,
// and a no-grade customer's next-grade D pieces never stop a workshop
// crystallizing D gear.
func TestLedgerNextGrade(t *testing.T) {
	var r *StoreRegistry
	setup := func(m *TravelMap) *StoreRegistry {
		if r == nil {
			nextGradeTravel(m)
			r = NewStoreRegistry(nil, m, 5, 150)
		}
		return r
	}
	fighter := nextGradeCustomer(t, 101, 38, 1, 30000, setup)
	novice := nextGradeCustomer(t, 102, 15, 0, 30000, setup)
	novice.cfg.Travel = fighter.cfg.Travel

	left := max(30000-fighter.floor(tierGear), 0)
	wantC := []gradePiece{
		{item: ngCChest, most: 40000, pays: min(40000, left)},
		{item: ngCLegs, most: 25000, pays: min(25000, left)},
		{item: ngCHelm, most: 9000, pays: min(9000, left)},
		{item: ngCGloves, most: 6000, pays: min(6000, left)},
		{item: ngCShield, most: 8000, pays: min(8000, left)},
		{item: ngCSword, most: 60000, pays: min(60000, left)},
	}
	slices.SortFunc(wantC, func(x, y gradePiece) int { return int(x.item - y.item) })
	if got := fighter.gradePieces(); !reflect.DeepEqual(got, wantC) {
		t.Fatalf("level 38 fighter's next-grade pieces %+v, want %+v", got, wantC)
	}
	fighter.publishDemand(t0)
	novice.publishDemand(t0)
	if got := r.board.nextGrade[101]; !reflect.DeepEqual(got, wantC) {
		t.Fatalf("board next grade %+v, want %+v", got, wantC)
	}
	if got := r.board.nextGrade[102]; len(got) != 2 || got[0].item != ngDChest || got[1].item != ngDLegs {
		t.Fatalf("no-grade customer's next-grade pieces %+v, want the D set", got)
	}

	r.rebuildLedger(t0)
	l := r.Ledger()
	for _, p := range wantC {
		it, ok := l.Item(p.item)
		if !ok || it.Units != 1 || it.Worth != p.most {
			t.Errorf("ledger piece %d: %+v, %v", p.item, it, ok)
		}
	}
	if it, _ := l.Item(ngCGloves); it.Source != SourceCrafted {
		t.Errorf("C gloves %+v, want crafted", it)
	}
	if it, _ := l.Item(ngCGlovesScroll); it.Units != 1 || it.Worth != 6000 {
		t.Errorf("C gloves' scroll %+v, want one at 6000", it)
	}

	// The brains' board: the same with no next-grade piece published.
	plain := NewStoreRegistry(nil, nil, 5, 150)
	plain.setDemand(101, fighter.demand.sent)
	plain.setDemand(102, novice.demand.sent)
	withGrade, _ := r.snapshot(0, t0)
	without, _ := plain.snapshot(0, t0)
	if !reflect.DeepEqual(withGrade.demand, without.demand) {
		t.Fatalf("demand with next-grade pieces %+v, without %+v", withGrade.demand, without.demand)
	}
	for _, d := range withGrade.demand {
		if d.item == ngDChest || slices.ContainsFunc(wantC, func(p gradePiece) bool { return p.item == d.item }) {
			t.Errorf("next-grade piece %d in the demand", d.item)
		}
	}

	w := newWorkshopBrain(t, time.Hour, time.Hour)
	w.cfg.Travel.gear[ngDChest] = gearItem{part: partChest, kind: "LIGHT", grade: 1}
	w.cfg.Travel.prices[ngDChest], w.cfg.Travel.prices[crystalD] = 7000, 600
	w.cfg.Travel.crystals = map[int32]crystalYield{ngDChest: {grade: 1, crystal: crystalD, count: 20}}
	w.world.Skills[skillCrystallize] = KnownSkill{ID: skillCrystallize, Level: 1}
	dChest := Item{ObjectID: 900, TemplateID: ngDChest, Count: 1}
	type reads struct {
		gear    map[int32]int64
		crystal bool
		shot    bool
	}
	read := func(v marketView) reads {
		w.board = v
		return reads{gear: w.workshopGear(), crystal: w.crystalWorth(dChest), shot: w.askedShot(soulshotD)}
	}
	got, want := read(withGrade), read(without)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("workshop reads %+v with next-grade pieces, %+v without", got, want)
	}
	if !got.crystal || got.gear[ngDChest] != 1 {
		t.Errorf("D chest crystallized %v, weighted %d: want crystallized and unweighted", got.crystal, got.gear[ngDChest])
	}
	// The pin's own check: a customer's demand piece does stop it.
	plain.setDemand(103, []demandPiece{{item: ngDChest, most: 7000, units: 1}})
	asked, _ := plain.snapshot(0, t0)
	if read(asked).crystal {
		t.Error("D chest crystallized while a customer demands it")
	}
}
