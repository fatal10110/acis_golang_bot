package rest

import (
	"reflect"
	"testing"
)

// TestNilReceivers calls each exported method of Rest on a nil receiver, with
// the zero value of every argument: none panics. The answers a caller reads are
// the off answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var r *Rest
	v := reflect.ValueOf(r)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Rest panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}

	if r.Resting() || r.Withheld(t0) {
		t.Error("a nil Rest rests")
	}
	if a, ok := r.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Rest = %v %v, want no match", a.Kind(), ok)
	}
	if r.Cause() != "" || r.Hooks() != nil {
		t.Error("a nil Rest has a cause or hooks")
	}
	r.Keep()
	if r.Resting() {
		t.Error("Keep started a rest on a nil Rest")
	}
}
