package newbie

import (
	"reflect"
	"testing"
)

// TestNilReceivers calls each exported method of Newbie on a nil receiver, with
// the zero value of every argument: none panics. The answers a caller reads are
// the off answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var n *Newbie
	v := reflect.ValueOf(n)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Newbie panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if n.Active() || n.Errand() != nil {
		t.Error("a nil Newbie is on a visit")
	}
	if a, ok := n.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Newbie = %v %v, want no match", a.Kind(), ok)
	}
	// A Newbie built with no world or persona is off too.
	var off Newbie
	if a, ok := off.Rule(t0); ok || a.Kind() != 0 || off.Active() {
		t.Error("a Newbie with no world is on")
	}
	off.Sent(Action{}, t0)
}
