package training

import (
	"reflect"
	"testing"
)

// TestNilReceivers calls each exported method of Training on a nil receiver, with
// the zero value of every argument: none panics. The answers a caller reads are
// the off answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var tr *Training
	v := reflect.ValueOf(tr)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Training panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if tr.Active() || tr.Hooks() != nil || tr.Errand() != nil {
		t.Error("a nil Training is on a visit")
	}
	if a, ok := tr.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Training = %v %v, want no match", a.Kind(), ok)
	}
	// One built with no world, persona, visitor or walker is off too.
	var off Training
	if a, ok := off.Rule(t0); ok || a.Kind() != 0 || off.Active() {
		t.Error("a Training with no world is on")
	}
	off.Sent(Action{}, t0)
	off.Event(nil, t0)
	off.Teleported(true)
}
