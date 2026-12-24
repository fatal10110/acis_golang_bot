package warehouse

import (
	"reflect"
	"testing"
)

// TestNilReceivers calls each exported method of Warehouse on a nil receiver, with
// the zero value of every argument: none panics. The answers a caller reads are the
// off answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var w *Warehouse
	v := reflect.ValueOf(w)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Warehouse panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if w.Running() || w.Pending() || w.Ahead(SourceStash) || w.OpenDue(t0) || w.StashOpen(t0) || w.HasStash() || w.NoPrivate(1) || w.CancelPrivate() {
		t.Error("a nil Warehouse answers true")
	}
	if w.Shunned(1, t0) {
		t.Error("a nil Warehouse shuns a keeper")
	}
	if w.Errand(nil) != nil || w.Hooks() != nil || w.StashRows() != nil || w.Stored() != nil {
		t.Error("a nil Warehouse holds an errand, hooks or rows")
	}
	if a, ok := w.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Warehouse = %v %v, want no match", a.Kind(), ok)
	}
	if a, ok := w.Step(t0); ok || a.Kind() != 0 {
		t.Errorf("Step of a nil Warehouse = %v %v, want no match", a.Kind(), ok)
	}
	if w.StartPrivate(SourceStash, Request{Look: true}, t0) || !w.RetryAt().IsZero() || w.From() != SourceLook {
		t.Error("a nil Warehouse starts a request")
	}
	if st := w.Stash(); st.Outcome != 0 || w.Private().Known || w.Clan().Known {
		t.Error("a nil Warehouse knows a warehouse")
	}
	// A Warehouse built with no world or persona is off too.
	var off Warehouse
	if a, ok := off.Rule(t0); ok || a.Kind() != 0 || off.Running() {
		t.Error("a Warehouse with no world is on")
	}
	off.Sent(Action{}, t0)
	off.Event(nil, t0)
	off.StashArrival()
	if off.StashRows() != nil || off.HasStash() || off.StartPrivate(SourceStash, Request{Look: true}, t0) {
		t.Error("a Warehouse with no world stashes or starts")
	}
}
