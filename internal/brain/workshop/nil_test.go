package workshop

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// callAll calls each exported method of v with the zero value of every argument and fails the test
// for one that panics.
func callAll(t *testing.T, v any) {
	t.Helper()
	rv := reflect.ValueOf(v)
	for i := range rv.NumMethod() {
		m, name := rv.Method(i), rv.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s of a %T panicked: %v", name, v, p)
				}
			}()
			m.Call(args)
		}()
	}
}

// TestNilReceivers calls each exported method of Workshop and Sessions on a nil receiver, with the
// zero value of every argument: none panics, and each answers as a feature that is off
// (docs/new-brain.md section 1, "A feature that is off").
func TestNilReceivers(t *testing.T) {
	var w *Workshop
	var s *Sessions
	callAll(t, w)
	callAll(t, s)
	if w.workshops() || w.Rotate(t0) || w.HuntOver(t0) || w.Call(t0) || w.Farms(t0) || w.WorkshopSessions() || w.Hooks() != nil || w.Sessions() != nil {
		t.Error("a nil Workshop is on")
	}
	if w.Learn(botclient.LearnResult{}) != 0 || w.Learnable(1) || w.ScrollRefused(1) || w.BuysScroll(1) || w.Aged(1) || w.Bought(1) {
		t.Error("a nil Workshop learns, buys a scroll or holds a mark")
	}
	if g := w.Gear(); g != nil {
		t.Errorf("Gear of a nil Workshop = %v, want none", g)
	}
	if a, ok := w.Rule(t0); ok || a.Kind() != botclient.ActHold {
		t.Errorf("Rule of a nil Workshop = %d %v, want no match", a.Kind(), ok)
	}
	if _, ok := w.Inspect(t0); ok {
		t.Error("a nil Workshop has an inspection")
	}
	if k, ok := s.Next(); ok || k != 0 || !s.Idle() {
		t.Errorf("a nil Sessions picks %d %v or is not idle", k, ok)
	}
	if r := w.Reads(); r.On == nil || r.On() || len(r.Keep().Materials) != 0 || r.Loot(Item{}) || r.Worth(Item{}) || r.Unwanted(Item{}) || r.Aged(1) || r.Bought(1) || r.BuyListable(1) {
		t.Error("the reads of a nil Workshop answer as a workshop")
	}
}

// TestOffReceivers: a Workshop built with no world and a persona with no town spells are off too:
// every method answers as the feature off, and none panics.
func TestOffReceivers(t *testing.T) {
	callAll(t, &Workshop{})
	r := newRig(t)
	r.cfg.Persona.Workshop.TownMax, r.cfg.Persona.Workshop.TownMin = 0, 0
	if r.ws.workshops() || r.ws.Rotate(t0) || r.ws.Call(t0) || r.ws.HuntOver(t0) {
		t.Error("a workshop with no town spell plays")
	}
	if a, ok := r.ws.Rule(t0); ok || a.Kind() != botclient.ActHold {
		t.Errorf("Rule with no town spell = %d %v, want no match", a.Kind(), ok)
	}
	// A workshop of a brain with the warehouse off reads its private store as empty.
	r = newRig(t)
	r.ws.d.Warehouse = nil
	if _, ok := r.ws.Inspect(t0); !ok {
		t.Error("a workshop with no warehouse has no inspection")
	}
}
