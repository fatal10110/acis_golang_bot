package status

import (
	"reflect"
	"testing"
)

// TestNilReceivers calls each exported method of Status on a nil receiver, with
// the zero value of every argument: none panics, and each answers as a feature
// that is off (docs/new-brain.md section 1, "A feature that is off").
func TestNilReceivers(t *testing.T) {
	var s *Status
	v := reflect.ValueOf(s)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Status panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}

	if s.NearestTown(Point{X: 1}) != nil {
		t.Error("a nil Status names a town")
	}
	if s.Hooks() != nil {
		t.Error("a nil Status has hooks")
	}
}
