package olympiad

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilReceivers calls each exported method of Olympiad on a nil receiver, with the
// zero value of every argument: none panics. The answers a caller reads are the off
// answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var o *Olympiad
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
					t.Errorf("%s on a nil Olympiad panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if o.InOlympiad(t0) || o.OlympiadFoe(t0) != 0 || o.NobleDue() {
		t.Error("a nil Olympiad is in a match or due noblesse")
	}
	if a, ok := o.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Olympiad = %v %v, want no match", a.Kind(), ok)
	}
	if _, ok := o.WaitRule(t0); ok {
		t.Error("WaitRule of a nil Olympiad holds")
	}
	if _, ok := o.EntryRule(t0); ok {
		t.Error("EntryRule of a nil Olympiad matches")
	}
	if !o.Wake(botclient.ExOlympiadMatchEnd{}, t0).IsZero() {
		t.Error("a nil Olympiad asks for a reaction")
	}
}

// TestBuiltWithNothing: an Olympiad built over no world or persona, as a set that names
// the feature without them would build it, matches no rule and is in no match.
func TestBuiltWithNothing(t *testing.T) {
	o := New(Deps{})
	if o.InOlympiad(t0) || o.OlympiadFoe(t0) != 0 || o.NobleDue() {
		t.Error("an Olympiad with no world is in a match")
	}
	for _, ev := range []botclient.Event{botclient.SystemMessage{ID: msgStadiumInS1Seconds}, botclient.ExOlympiadMatchEnd{}} {
		if !o.Wake(ev, t0).IsZero() {
			t.Errorf("Wake(%T) of an Olympiad with no world asks for a reaction", ev)
		}
	}
	if _, ok := o.Rule(t0); ok {
		t.Error("Rule matches with no world")
	}
	if _, ok := o.WaitRule(t0); ok {
		t.Error("WaitRule holds with no world")
	}
	if _, ok := o.EntryRule(t0); ok {
		t.Error("EntryRule matches with no world")
	}
}
