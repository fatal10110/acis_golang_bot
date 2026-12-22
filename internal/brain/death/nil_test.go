package death

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestNilReceivers calls each exported method of Death on a nil receiver, with
// the zero value of every argument: none panics. The answers a caller reads
// are the off answers of docs/new-brain.md section 1 ("A feature that is
// off").
func TestNilReceivers(t *testing.T) {
	var d *Death
	v := reflect.ValueOf(d)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s on a nil Death panicked: %v", name, r)
				}
			}()
			m.Call(args)
		}()
	}

	if d.Hooks() != nil {
		t.Error("a nil Death hands out hooks to set")
	}
	if a, ok := d.Rule(t0); ok || a.Kind() != botclient.ActHold {
		t.Errorf("Rule = %v %v, want no match", a.Kind(), ok)
	}
	if a, ok := d.Leader(t0); ok || a.Kind() != botclient.ActHold {
		t.Errorf("Leader = %v %v, want no match", a.Kind(), ok)
	}
	if d.EnteredDead(botclient.Die{}) || d.Broke(t0) || d.Shuns(wolfNPC, t0) || d.Bars(&datapack.Spot{}, t0) {
		t.Error("a nil Death answers as a death that is on")
	}
	if got := d.PenaltyMark(); got.Known || got.Level != 0 {
		t.Errorf("PenaltyMark = %+v, want the zero mark", got)
	}
	if got := d.Watch(); got.ID != 0 || !got.Lost.IsZero() {
		t.Errorf("Watch = %+v, want the zero watch", got)
	}
}
