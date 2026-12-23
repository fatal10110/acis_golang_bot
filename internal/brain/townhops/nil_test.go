package townhops

import (
	"reflect"
	"testing"
	"time"
)

// TestNilReceivers calls each exported method of TownHops on a nil receiver,
// with the zero value of every argument: none panics. The answers a caller reads
// are the off answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var th *TownHops
	v := reflect.ValueOf(th)
	if v.NumMethod() == 0 {
		t.Fatal("no exported method")
	}
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil TownHops panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	now := at(time.Hour)
	if th.PlanHop(now) || th.Rotate(now) || th.TownSpell() || th.FarmSpell() || th.FarmOver(now) {
		t.Error("a nil TownHops plans a hop or holds a spell")
	}
	if p, ok := th.Town(town); ok || p != (Point{}) {
		t.Errorf("Town of a nil TownHops = %+v %v, want none", p, ok)
	}
	th.FarmNow(now)

	// A TownHops built with no world is off too.
	off := New(Deps{})
	if off.PlanHop(now) || off.Rotate(now) || off.TownSpell() || off.FarmOver(now) {
		t.Error("a TownHops with no world plans a hop or holds a spell")
	}
	if _, ok := off.Town(town); ok {
		t.Error("a TownHops with no world has a town")
	}
	off.FarmNow(now)
}

// TestOffWithoutBelow holds a TownHops whose trip, spots and status are off
// (nil): it answers as a feature that is off where it needs them and does not
// panic.
func TestOffWithoutBelow(t *testing.T) {
	r := newRig(t, 50000)
	r.spotAt(0)
	r.th.d.Trip, r.th.d.Spots, r.th.d.Status = nil, nil, nil
	due := at(time.Hour)
	r.th.hopAt = due
	if r.th.PlanHop(due) {
		t.Error("a hop with no trip")
	}
	if _, ok := r.th.Town(town); ok {
		t.Error("a town centre with no status")
	}
	// The rotation runs without the spots, which have no spot to give up.
	r.p.Town = rotaPolicy(time.Minute, time.Minute)
	r.th.farm, r.th.until = true, due.Add(-time.Second)
	r.moveTo(town)
	if !r.th.Rotate(due) {
		t.Error("the rotation did not reach its town spell")
	}
}
