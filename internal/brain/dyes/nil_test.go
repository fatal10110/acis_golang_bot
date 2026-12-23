package dyes

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilReceivers calls each exported method of Dyes on a nil receiver, with the zero
// value of every argument: none panics. The answers a caller reads are the off answers of
// docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var d *Dyes
	v := reflect.ValueOf(d)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Dyes panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if d.Active() || d.Errand() != nil || d.PlannedDye(4445) || d.Wants() != nil {
		t.Error("a nil Dyes is on")
	}
	if a, ok := d.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Dyes = %v %v, want no match", a.Kind(), ok)
	}
	// A Dyes built with no world or persona is off too, and so are its handlers.
	var off Dyes
	if a, ok := off.Rule(t0); ok || a.Kind() != 0 || off.Active() || off.Wants() != nil || off.PlannedDye(4445) {
		t.Error("a Dyes with no world is on")
	}
	off.Sent(Action{}, t0)
	off.Page(botclient.NpcHtmlMessage{})
	off.Refused(msgCantDrawSymbol, t0)
	off.List(botclient.HennaEquipList{})
	off.Answered()
	off.Settled()
	off.Teleported()
}
