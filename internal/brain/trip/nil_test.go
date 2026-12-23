package trip

import (
	"reflect"
	"testing"
)

// TestNilReceivers calls each exported method of Trip on a nil receiver, with
// the zero value of every argument: none panics. The answers a caller reads are
// the off answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var tr *Trip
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
					t.Errorf("%s on a nil Trip panicked: %v", name, p)
				}
			}()
			if m.Type().IsVariadic() {
				m.CallSlice(args)
				return
			}
			m.Call(args)
		}()
	}
	if tr.Active() || tr.Gone() || tr.Follow() || tr.Onward() != 0 || tr.Price() != 0 || tr.Hooks() != nil || tr.Fare() != nil {
		t.Error("a nil Trip is on a trip")
	}
	if a, ok := tr.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Trip = %v %v, want no match", a.Kind(), ok)
	}
	if tr.PlanPath(zeroNav(), t0, nil, 0) || tr.StarterTrip(zeroNav(), t0, 0) || tr.LowerTrip(zeroNav(), t0, 0) {
		t.Error("a nil Trip planned a trip")
	}
	if town := tr.EscapeTown(Point{}); town != nil || tr.TripStart() != nil {
		t.Error("a nil Trip knows a town")
	}
	if back, ok := tr.WayBack(Point{}); back != 0 || !ok || !tr.FarmsNear(Point{}) {
		t.Errorf("WayBack of a nil Trip = %d %v, want none kept", back, ok)
	}
	if f, ok := tr.TownFare(Point{}, Point{}); f != 0 || ok {
		t.Errorf("TownFare of a nil Trip = %d %v", f, ok)
	}
}
