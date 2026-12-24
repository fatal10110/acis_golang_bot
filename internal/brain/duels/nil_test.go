package duels

import (
	"reflect"
	"testing"
)

// TestNilReceivers calls each exported method of Duels on a nil receiver, with the zero value of
// every argument: none panics, and the answers a caller reads are the off answers of
// docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var d *Duels
	v := reflect.ValueOf(d)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Duels panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if a, ok := d.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Duels = %v %v, want no match", a.Kind(), ok)
	}
	if d.PartyDuelLive(foeID, t0) {
		t.Error("a nil Duels holds a party duel's foe live")
	}
	if d.Hooks() != nil {
		t.Error("a nil Duels has hooks")
	}
}

// TestBuiltWithNothing: a Duels built over no world, persona, pvp or combat, as the
// always part builds it for a set that names none of them, matches no rule and holds
// no foe.
func TestBuiltWithNothing(t *testing.T) {
	d := New(Deps{})
	if a, ok := d.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule = %v %v, want no match", a.Kind(), ok)
	}
	if d.PartyDuelLive(foeID, t0) {
		t.Error("a foe is live with no world")
	}
}
