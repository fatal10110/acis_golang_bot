package partyrooms

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilReceivers calls each exported method of Rooms on a nil receiver, with the zero value of
// every argument: none panics, and the answers a caller reads are the off answers of
// docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var r *Rooms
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
					t.Errorf("%s on a nil Rooms panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if a, ok := r.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Rooms = %v %v, want no match", a.Kind(), ok)
	}
	if a, ok := r.AnswerInvite(t0); ok || a.Kind() != 0 {
		t.Errorf("AnswerInvite of a nil Rooms = %v %v, want no match", a.Kind(), ok)
	}
	if r.Hooks() != nil {
		t.Error("a nil Rooms has hooks")
	}
	var zero botclient.Action
	r.Sent(zero, t0)
	r.Event(botclient.ExClosePartyRoom{}, t0)
}
