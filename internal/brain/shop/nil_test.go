package shop

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestNilReceivers calls each exported method of Shop on a nil receiver, with the
// zero value of every argument: none panics. The answers a caller reads are the
// off answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var s *Shop
	v := reflect.ValueOf(s)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s on a nil Shop panicked: %v", name, r)
				}
			}()
			m.Call(args)
		}()
	}
	if s.Hooks() != nil {
		t.Error("a nil Shop hands out hooks to set")
	}
	if s.Reserve() != 0 || s.Floor(0) != 0 || s.Wants(true) != nil || s.ShopWants(true) != nil || s.DueWants(true) != nil {
		t.Error("a nil Shop budgets")
	}
	if s.BuyRows(botwire.BuyList{Money: 100}) != nil || s.SellRows(botwire.SellList{}) != nil || len(s.Junk()) != 0 {
		t.Error("a nil Shop buys or sells")
	}
	if s.Keeps(adenaID) || s.KeepsItem(Item{TemplateID: adenaID}) || s.Uses(soe) || s.Piece(shortSword) || s.ListWanted(merchant, 1) {
		t.Error("a nil Shop keeps")
	}
	if s.ReagentNeeds() != nil || s.ReagentWants() != nil || s.CubicWants() != nil || s.ReagentShort() || s.UsesReagent(spiritOre) {
		t.Error("a nil Shop wants reagents")
	}
	if s.BowArrows() != 0 || s.NextBowArrows() != 0 || s.ArrowWants() != nil || s.NextWeapon().ObjectID != 0 || s.BooksArrived() {
		t.Error("a nil Shop wants arrows")
	}
	if r, ok := s.ArrowRow(arrow); ok || r.Count != 0 {
		t.Error("a nil Shop buys arrows")
	}
	if s.Active() || s.Rounds() != 0 || s.Errand(nil) != nil || s.Event(botclient.ItemList{}) {
		t.Error("a nil Shop runs a visit")
	}
	if a, ok := s.Rule(t0); ok || a.Kind() != 0 {
		t.Error("a nil Shop acts")
	}
	s.DueNow()
	s.ArmedBow(Item{TemplateID: bow})
	s.Teleported(t0)
	s.Sent(botclient.Action{}, t0)
	s.WantBook(1)
	s.MarkUnsellable(map[int32]Item{1: {TemplateID: 2}})
	s.Wire(nil, nil, nil)
}

// TestOffDeps checks a shop with no world, or with no lower package, answers
// without panicking: the packages it reads down are each nil-safe.
func TestOffDeps(t *testing.T) {
	if got := New(Deps{}).Wants(true); got != nil {
		t.Errorf("Wants with no world = %v, want none", got)
	}
	r := newRig(t, nil)
	r.s = New(Deps{World: r.w, Persona: r.p})
	r.bag(adena(100000))
	if got := r.s.Wants(true); len(got) != 0 {
		t.Errorf("Wants with no lower package = %v, want none", got)
	}
	if got := r.s.BuyRows(window(100000, sells(soe, soePrice))); got != nil {
		t.Errorf("BuyRows with nothing wanted = %v, want none", got)
	}
	if got := r.s.Reserve(); got != 1000 {
		t.Errorf("Reserve with no travel map = %d, want KeepAdena 1000", got)
	}
}
