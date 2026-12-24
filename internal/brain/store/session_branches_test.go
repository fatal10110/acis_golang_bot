package store

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestCountedFees: a workshop counts the fees only while its store is listed or open, once a
// session.
func TestCountedFees(t *testing.T) {
	s := newMfRig(t)
	s.rig.s.adenaAtOpen = 400
	s.rig.s.setStep(manage)
	s.ss.Counted(Manufacture)
	if s.rig.s.Fees() != 0 {
		t.Errorf("fees %d counted before the list went out, want none", s.rig.s.Fees())
	}
	s.rig.s.setStep(open)
	s.ss.Counted(Manufacture)
	if s.rig.s.Fees() != 600 {
		t.Errorf("fees %d, want the 600 adena past the opening's", s.rig.s.Fees())
	}
	s.ss.Counted(Sell)
	if s.rig.s.Fees() != 600 {
		t.Errorf("fees %d after the loot sell store counted, want the workshop's alone", s.rig.s.Fees())
	}
	var off *Sessions
	off.Counted(Buy)
	off.Counted(Manufacture)
}

// TestPublishWorkshop: a workshop's listing names the Create Item level of its book page: the common
// page its own skill's.
func TestPublishWorkshop(t *testing.T) {
	s := newMfRig(t)
	s.w.Skills[1320] = botclient.KnownSkill{ID: 1320, Level: 3}
	s.ss.workshopRows()
	var l Listing
	s.ss.Publish(&l)
	if l.Kind() != botclient.StoreKindManufacture || l.CreateItem() != 1 || l.MaxMP() != 300 || len(l.Craft()) != 2 {
		t.Errorf("dwarven listing kind %d level %d maxMP %d rows %d, want the workshop's with level 1 and its two rows", l.Kind(), l.CreateItem(), l.MaxMP(), len(l.Craft()))
	}
	s.ss.craft.dwarven = false
	l = Listing{}
	s.ss.Publish(&l)
	if l.CreateItem() != 3 {
		t.Errorf("common listing level %d, want the common craft's 3", l.CreateItem())
	}
}

// TestDropGivesTheClaimBack: a pick that cannot open gives the place it holds back.
func TestDropGivesTheClaimBack(t *testing.T) {
	s := newSessionRig(t, nil, adena(1000))
	s.w.Recipes = botclient.RecipeBook{}
	s.stoodAt = at(-3600e9)
	id, ok := s.cfg.Stores.Claim(Point{}, true)
	if !ok {
		t.Fatal("no place to claim")
	}
	s.rig.s.claim, s.rig.s.claimed = id, true
	s.rig.s.Pick(Manufacture)
	if _, ok := s.decide(at(1e9)); ok {
		t.Fatal("a workshop with no recipe opened")
	}
	if s.rig.s.claimed {
		t.Error("the dropped pick still holds its place")
	}
}

// TestListedKeyOfValuableRows: the store keeps the template and enchant of the object each valuable
// row lists, which the valuables read back through ListedKey.
func TestListedKeyOfValuableRows(t *testing.T) {
	r := newRig(t, 1000, adena(1000), botclient.Item{ObjectID: 200, TemplateID: 9999, Count: 2, Enchant: 2})
	r.s.Hooks().ValuableRows = func([]botclient.StoreItem, *int64) []Row {
		return []Row{{Object: 200, Count: 2, Price: 150}}
	}
	room := int64(1 << 30)
	r.s.valuableRows(&room)
	r.s.setStep(open)
	if p, ok := r.s.ListedKey(9999, 2); !ok || p != 150 {
		t.Errorf("ListedKey = %d %v, want the row's 150", p, ok)
	}
	if _, ok := r.s.ListedKey(9999, 0); ok {
		t.Error("the row is listed at another enchant")
	}
	if _, ok := r.s.ListedKey(0, 2); ok {
		t.Error("the row is listed under no template")
	}
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1000), {ObjectID: 200, TemplateID: 9999, Count: 0, Enchant: 2}}}, t0)
	if _, ok := r.s.ListedKey(9999, 2); ok {
		t.Error("the row is listed with no unit of its object left")
	}
}

// TestValuableRowsBranches: a hook the valuables did not set, and a released entry whose object the
// store does not hold released.
func TestValuableRowsBranches(t *testing.T) {
	v := newValuablesRig(t, adena(1000), botclient.Item{ObjectID: 9701, TemplateID: swordT, Count: 4})
	cands := v.cands(botclient.Item{ObjectID: 9701, TemplateID: swordT, Count: 4})
	room := int64(1 << 30)
	v.rig.s.Hooks().Released = func(botclient.Item) bool { return false }
	if got := v.ss.ValuableRows(cands, &room); got != nil {
		t.Errorf("rows %+v of an object not released, want none", got)
	}
	for name, unset := range map[string]func(){
		"no score order": func() { v.ss.r.ByScore = nil },
		"no floor":       func() { v.ss.r.ValuableFloor = nil },
	} {
		v = newValuablesRig(t, adena(1000), botclient.Item{ObjectID: 9701, TemplateID: swordT, Count: 4})
		unset()
		room = 1 << 30
		if got := v.ss.ValuableRows(cands, &room); got != nil {
			t.Errorf("%s: rows %+v, want none", name, got)
		}
	}
}
