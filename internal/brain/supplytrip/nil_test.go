package supplytrip

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// TestNilReceivers calls each exported method of SupplyTrip on a nil receiver, with
// the zero value of every argument: none panics. The answers a caller reads are the
// off answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var s *SupplyTrip
	v := reflect.ValueOf(s)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s on a nil SupplyTrip panicked: %v", name, r)
				}
			}()
			m.Call(args)
		}()
	}
	now := time.Now()
	if s.Hooks() != nil || s.Errand(nil) != nil {
		t.Error("a nil SupplyTrip hands out hooks to set or an errand")
	}
	if s.Active() || s.Escaping(now) || s.Preparing() || s.PrepArmed() || s.Walks() || s.LoadSendsHome() {
		t.Error("a nil SupplyTrip holds, prepares, walks or sends home")
	}
	if s.TripCause() != trip.CauseNone {
		t.Error("a nil SupplyTrip has a cause")
	}
	if a, ok := s.Rule(now); ok || a.Kind() != 0 {
		t.Error("a nil SupplyTrip has a row")
	}
	if a, ok := s.EscapeRule(now); ok || a.Kind() != 0 {
		t.Error("a nil SupplyTrip holds the rows")
	}
}
