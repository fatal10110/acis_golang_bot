package gear

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilReceivers calls each exported method of Gear on a nil receiver, with the zero
// value of every argument: none panics. The answers a caller reads are the off answers
// of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var g *Gear
	v := reflect.ValueOf(g)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s on a nil Gear panicked: %v", name, r)
				}
			}()
			m.Call(args)
		}()
	}
	var w Worn
	it := Item{TemplateID: 1, ObjectID: 2}
	if g.Hooks() != nil {
		t.Error("a nil Gear hands out hooks to set")
	}
	if g.Worn() != (Worn{}) || g.Grade() != 0 || g.Plans() != 0 || g.Refused(1) {
		t.Error("a nil Gear wears or plans")
	}
	if g.Beats(1) || g.Upgrade(it, &w) || g.WearsNext(it) || g.WearsKept(it) || g.BeatsWorn(1) || g.KeepsForSet(it) || g.SpareSetPiece(it) || g.FallsBack(it) {
		t.Error("a nil Gear beats or keeps")
	}
	if g.NextWeapon().ObjectID != 0 || g.KeptWeapon(&w).ObjectID != 0 || g.SetBonus(&w) != 0 {
		t.Error("a nil Gear has a weapon next or a set bonus")
	}
	if ids, set := g.Plan(); ids != nil || set != nil {
		t.Error("a nil Gear plans")
	}
	if goal, set := g.Goal(); goal != nil || set != nil {
		t.Error("a nil Gear has a goal")
	}
	if ids, set := g.ShopPlan(); ids != nil || set != nil {
		t.Error("a nil Gear has a shop plan")
	}
	if g.Jump() != nil || g.ShopGoal() != nil || g.Wants() != nil || g.PlanPieces() != nil {
		t.Error("a nil Gear saves or buys")
	}
	if g.Price([]int32{1}) != 0 || g.Spend([]int32{1}) != 0 || g.PiecePrice(1) != 0 {
		t.Error("a nil Gear prices")
	}
	if g.Planning() {
		t.Error("a nil Gear is planning")
	}
	if ids, ok := g.LastPlan(); ids != nil || ok {
		t.Error("a nil Gear has a last plan")
	}
	g.Refuse(1)
	g.Wire(nil, nil, nil)
}

// TestOffDeps checks a gear with no world, or with no lower package, answers without
// panicking: the packages it reads down are each nil-safe.
func TestOffDeps(t *testing.T) {
	g := New(Deps{})
	if g.Beats(1) || g.Worn() != (Worn{}) {
		t.Error("a gear with no world beats or wears")
	}
	_ = botclient.SlotCount
}
