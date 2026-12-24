package arena

import (
	"reflect"
	"testing"
	"time"
)

// TestNilReceivers calls each exported method of Arena on a nil receiver, with the zero value of every
// argument: none panics. The answers a caller reads are the off answers of docs/new-brain.md section 1
// ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var a *Arena
	v := reflect.ValueOf(a)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Arena panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if a.Active() {
		t.Error("a nil Arena is on a trip")
	}
	if e := a.Errand(); e != nil {
		t.Errorf("a nil Arena holds the errand %v", e)
	}
	for name, rule := range map[string]func(time.Time) (Action, bool){"Rule": a.Rule, "LeaveRule": a.LeaveRule, "FightRule": a.FightRule} {
		if _, ok := rule(t0); ok {
			t.Errorf("%s of a nil Arena matches", name)
		}
	}
}

// TestBuiltWithNothing: an Arena built over no world, persona or configuration, as a set that names the
// feature without them would build it, matches no rule and is on no trip.
func TestBuiltWithNothing(t *testing.T) {
	a := New(Deps{})
	if a.Active() {
		t.Error("an Arena with no world is on a trip")
	}
	a.End(t0)
	a.Warped(false, t0, false)
	if _, ok := a.Rule(t0); ok {
		t.Error("Rule matches with no world")
	}
	if _, ok := a.LeaveRule(t0); ok {
		t.Error("LeaveRule matches with no world")
	}
	if _, ok := a.FightRule(t0); ok {
		t.Error("FightRule matches with no world")
	}
}

// TestErrand: the arena is a counted errand that is no town errand, holds no visit and is not ended by
// the party's town drop.
func TestErrand(t *testing.T) {
	r := newRig(t, 0)
	e := r.a.Errand()
	if e.Name() != ErrandName || e.Name() != "arena" || e.Town() || e.Active() || len(e.Visits()) != 0 {
		t.Errorf("the arena errand at rest is %q town=%v active=%v visits=%d", e.Name(), e.Town(), e.Active(), len(e.Visits()))
	}
	r.a.t.since = t0
	e.Drop()
	if !e.Active() || !r.a.Active() {
		t.Error("the party's town drop ended the arena trip")
	}
}
