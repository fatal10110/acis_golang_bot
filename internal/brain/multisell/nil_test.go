package multisell

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilMultisell calls each exported method of Multisell on a nil receiver, and on one
// built from no dependencies, with the zero value of every argument: none panics. The
// answers a caller reads are the off answers of docs/new-brain.md section 1 ("A feature
// that is off").
func TestNilMultisell(t *testing.T) {
	for name, m := range map[string]*Multisell{"nil": nil, "empty": New(Deps{})} {
		v := reflect.ValueOf(m)
		for i := range v.NumMethod() {
			meth, mname := v.Method(i), v.Type().Method(i).Name
			args := make([]reflect.Value, meth.Type().NumIn())
			for j := range args {
				args[j] = reflect.Zero(meth.Type().In(j))
			}
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("%s on a %s Multisell panicked: %v", mname, name, r)
					}
				}()
				meth.Call(args)
			}()
		}
	}
}

// TestOff holds the off answers of a nil Multisell, which is the feature off, and of one
// with no world: no rule acts, no hook answers, nothing is kept, wanted or planned.
func TestOff(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	var w botclient.Worn
	for name, m := range map[string]*Multisell{"nil": nil, "empty": New(Deps{})} {
		if a, ok := m.ShadowRule(now); ok || a.Kind() != 0 {
			t.Errorf("%s: the shadow rule acts", name)
		}
		if a, ok := m.ExchangeRule(now); ok || a.Kind() != 0 {
			t.Errorf("%s: the exchange rule acts", name)
		}
		if m.ShadowToWear(&w).ObjectID != 0 || m.KeptOverShadow(&w).ObjectID != 0 || m.NextShadow().ObjectID != 0 {
			t.Errorf("%s: a shadow weapon is worn or kept", name)
		}
		if _, ok := m.Inspection(now); ok {
			t.Errorf("%s: a rental is inspected", name)
		}
		if _, ok := m.OfferFor(1); ok || m.Via(1) || m.Keeps(1) || m.Wants() != nil || m.Refused() != nil {
			t.Errorf("%s: an exchange is offered, planned, kept or wanted", name)
		}
		if _, ok := m.Planned(); ok {
			t.Errorf("%s: an exchange is planned", name)
		}
		if _, ok := m.MultisellTown(); ok {
			t.Errorf("%s: a trip town is named", name)
		}
		if got := m.MerchantGoal([]int32{4, 5}); len(got) != 2 || got[0] != 4 || got[1] != 5 {
			t.Errorf("%s: the merchant goal is %v, want it as it is", name, got)
		}
	}
	var m *Multisell
	if m.Hooks() != nil || m.ShadowErrand() != nil || m.ExchangeErrand() != nil {
		t.Error("a nil Multisell hands out hooks or errands")
	}
}
