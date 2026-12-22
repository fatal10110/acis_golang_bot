package deathpenalty

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilReceivers calls each exported method of Deathpenalty on a nil
// receiver, with the zero value of every argument: none panics. The answers a
// caller reads are the off answers of docs/new-brain.md section 1 ("A feature
// that is off").
func TestNilReceivers(t *testing.T) {
	var p *Deathpenalty
	v := reflect.ValueOf(p)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s on a nil Deathpenalty panicked: %v", name, r)
				}
			}()
			m.Call(args)
		}()
	}
	if p.Hooks() != nil {
		t.Error("a nil Deathpenalty hands out hooks to set")
	}
	if a, ok := p.Rule(t0); ok || a.Kind() != botclient.ActHold {
		t.Errorf("Rule = %v %v, want no match", a.Kind(), ok)
	}
	if p.Trip() || p.Wants() != nil || p.Keeps(recoveryNoGrade) {
		t.Error("a nil Deathpenalty answers as a feature that is on")
	}
}
