package enchant

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilReceivers calls each exported method of Enchant on a nil receiver, with the zero
// value of every argument: none panics. The answers a caller reads are the off answers of
// docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var e *Enchant
	v := reflect.ValueOf(e)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Enchant panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if e.Active() || e.Errand() != nil || e.Hooks() != nil || e.InTown(t0) {
		t.Error("a nil Enchant is on")
	}
	if a, ok := e.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Enchant = %v %v, want no match", a.Kind(), ok)
	}
	// An Enchant built with no world or persona is off too, handlers and all.
	var off Enchant
	if a, ok := off.Rule(t0); ok || a.Kind() != 0 || off.Active() || off.InTown(t0) {
		t.Error("an Enchant with no world is on")
	}
	off.Sent(Action{}, t0)
	off.Chosen(botclient.ChooseInventoryItem{})
	off.Result(botclient.EnchantResult{}, t0)
}
