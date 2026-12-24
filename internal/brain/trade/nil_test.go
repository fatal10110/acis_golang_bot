package trade

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilReceivers calls each exported method of Trade on a nil receiver, with the zero value
// of every argument: none panics. The answers a caller reads are the off answers of
// docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var tr *Trade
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
					t.Errorf("%s on a nil Trade panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if tr.Hooks() != nil || tr.HandoverHanded() || tr.ClaimLive(t0) || tr.HandoverHolds(t0) {
		t.Error("a nil Trade is on")
	}
	if tr.TakesHandover(Handover{}) {
		t.Error("a nil Trade takes a hand-over")
	}
	if a, ok := tr.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Trade = %v %v, want no decision", a.Kind(), ok)
	}
	if a, ok := tr.HandoverRule(t0); ok || a.Kind() != 0 {
		t.Errorf("HandoverRule of a nil Trade = %v %v, want no decision", a.Kind(), ok)
	}
	if a, ok := tr.HandoverStoreRule(t0); ok || a.Kind() != 0 {
		t.Errorf("HandoverStoreRule of a nil Trade = %v %v, want no decision", a.Kind(), ok)
	}
	if town, ok := tr.BoardTown(t0); ok || town != 0 {
		t.Errorf("BoardTown of a nil Trade = %d %v, want none", town, ok)
	}
	// The hand-over's state of a nil Trade is one nothing reads: a write goes nowhere.
	tr.Hand().Post = true
	tr.Arrived()
	if tr.Hand().Post {
		t.Error("a write to a nil Trade's hand-over stayed")
	}
	// A Trade built with no world or persona is off too, and so are its handlers.
	var off Trade
	if a, ok := off.Rule(t0); ok || a.Kind() != 0 || off.ClaimLive(t0) || off.HandoverHolds(t0) {
		t.Error("a Trade with no world is on")
	}
	off.Sent(Action{}, t0)
	off.Done(botclient.SendTradeDone{}, t0)
	off.Message(botclient.SystemMessage{}, t0)
}
