package valuables

import (
	"reflect"
	"testing"
	"time"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

// TestNilReceivers calls every exported method of a nil Valuables with zero arguments: none
// panics, and each answers as a feature that is off.
func TestNilReceivers(t *testing.T) {
	var v *Valuables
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
					t.Errorf("%s on a nil Valuables panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if v.Hooks() != nil || v.Valuable(Item{}) || v.ValuableUnworn(Item{}) || v.Ledger() != nil || v.Held() != nil {
		t.Error("a nil Valuables is on")
	}
	var off Valuables
	off.Wire()
	off.Sync(t0)
	if off.Valuable(Item{}) || off.Ledger() != nil {
		t.Error("a Valuables with no world is on")
	}
}
