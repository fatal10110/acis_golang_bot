package orders

import (
	"reflect"
	"testing"
)

// TestNilReceivers calls each exported method of Orders on a nil receiver, with
// the zero value of every argument: none panics, and each answers as the
// feature off (docs/new-brain.md section 1, "A feature that is off").
func TestNilReceivers(t *testing.T) {
	var o *Orders
	v := reflect.ValueOf(o)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Orders panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}

	if o.Followed() != 0 || o.Following() != 0 || o.Assisted() != 0 || o.Assisting() != 0 {
		t.Error("a nil Orders follows or assists")
	}
	if a, tgt := o.Assist(); a != 0 || tgt != 0 {
		t.Errorf("Assist of a nil Orders = %d, %d", a, tgt)
	}
	if o.Staying() || o.Whispered() || o.Withdrawing() || o.Replying() || o.Standing().Kind != 0 {
		t.Error("a nil Orders holds an order")
	}
	if a, ok := o.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Orders = %v %v", a.Kind(), ok)
	}
	if _, ok := o.StayRule(t0); ok {
		t.Error("StayRule of a nil Orders matched")
	}
	if o.Hooks() != nil {
		t.Error("a nil Orders has hooks")
	}
	o.Withdraw()
	if o.Withdrawing() {
		t.Error("Withdraw set a flag on a nil Orders")
	}
}
