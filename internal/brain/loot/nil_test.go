package loot

import (
	"reflect"
	"testing"
)

// TestNilReceivers calls each exported method of Loot on a nil receiver, with
// the zero value of every argument: none panics. The answers a caller reads are
// the off answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var l *Loot
	v := reflect.ValueOf(l)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Loot panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}

	for name, rule := range map[string]func() (Action, bool){
		"Rule":           func() (Action, bool) { return l.Rule(t0) },
		"Overweight":     func() (Action, bool) { return l.Overweight(t0) },
		"OverweightHold": func() (Action, bool) { return l.OverweightHold(t0) },
	} {
		if a, ok := rule(); ok || a.Kind() != 0 {
			t.Errorf("%s of a nil Loot = %v %v, want no match", name, a.Kind(), ok)
		}
	}
	if l.Queued(t0) || l.Fits(GroundItem{}) || l.Own(1) || l.Hooks() != nil {
		t.Error("a nil Loot queues, fits, owns or has hooks")
	}
	l.Requeue(1, true)
	if l.Own(1) {
		t.Error("Requeue queued on a nil Loot")
	}
}
