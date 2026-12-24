package project

import (
	"reflect"
	"testing"
	"time"
)

// TestNilProject calls every exported method on a nil *Project with zero arguments: each answers its
// off value and none panics (a feature that is off is a nil pointer to its callers).
func TestNilProject(t *testing.T) {
	var p *Project
	v := reflect.ValueOf(p)
	typ := v.Type()
	if typ.NumMethod() == 0 {
		t.Fatal("no exported methods")
	}
	for i := range typ.NumMethod() {
		m := typ.Method(i)
		t.Run(m.Name, func(t *testing.T) {
			args := make([]reflect.Value, m.Type.NumIn()-1)
			for j := range args {
				args[j] = reflect.Zero(m.Type.In(j + 1))
			}
			v.Method(i).Call(args)
		})
	}
}

// TestNilAnswers is what the off project answers.
func TestNilAnswers(t *testing.T) {
	var p *Project
	now := at(time.Hour)
	if p.On() || p.Keeps(scProd) || p.KeepSet() != nil || p.Hunt() != nil || p.Units() != nil || p.Lacks(true) != nil || p.Wants() != nil {
		t.Error("a nil project keeps, hunts, lacks or wants something")
	}
	if recipe, product := p.Open(); recipe != 0 || product != 0 {
		t.Errorf("Open() = %d %d", recipe, product)
	}
	if p.Recipe() != 0 || p.Scroll() != 0 || p.PostScrollSale(now) || p.SaleTown(now) != (Point{}) {
		t.Error("a nil project names a recipe, a scroll or a sale")
	}
	if got := p.HandoverOrder([]Handover{{}}); len(got) != 1 {
		t.Errorf("HandoverOrder = %v, want the board's order", got)
	}
	if _, ok := p.Inspection(); p.Status() != nil || ok {
		t.Error("a nil project reports a status")
	}
	if p.Complete() || p.Orderable(nil, nil, now) || p.More() || p.ClanRows() != nil || p.WorkshopOrder(nil, nil, nil) || p.Share(10) != 0 || p.Unsaved([]int32{1}) == nil {
		t.Error("a nil project is complete, orderable or has rows")
	}
}
