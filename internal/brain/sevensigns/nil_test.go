package sevensigns

import (
	"reflect"
	"testing"
)

// TestNilReceivers calls each exported method of SevenSigns on a nil receiver, with
// the zero value of every argument: none panics. The answers a caller reads are the
// off answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var s *SevenSigns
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
					t.Errorf("%s on a nil SevenSigns panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if s.Active() || s.Enters(2, t0) || s.Farms("ssq_event", t0) {
		t.Error("a nil SevenSigns is on a visit, enters or farms")
	}
	if a, ok := s.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil SevenSigns = %v %v, want no match", a.Kind(), ok)
	}
	// A SevenSigns built with no world or persona is off too.
	var off SevenSigns
	if a, ok := off.Rule(t0); ok || a.Kind() != 0 || off.Active() || off.Enters(2, t0) || off.Farms("ssq_event", t0) {
		t.Error("a SevenSigns with no world is on")
	}
	off.Sent(Action{}, t0)
	off.Refused(2, t0)
}
