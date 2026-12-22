package shots

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilReceivers calls each exported method of Shots on a nil receiver, with
// the zero value of every argument: none panics. The answers a caller reads are
// the off answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var s *Shots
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
					t.Errorf("%s on a nil Shots panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}

	if a, ok := s.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Shots = %v %v, want no match", a.Kind(), ok)
	}
	w := Weapon{Soulshots: 1, Spiritshots: 1}
	if s.Hooks() != nil || s.Table() != nil || s.Kinds() != nil || s.ShotsFor(w) != nil || s.Weapons() != nil || s.Meter() != nil || s.Wants() != nil {
		t.Error("a nil Shots holds a hook, a table, a shot or a weapon")
	}
	if _, ok := s.Worn(); ok || s.Use() != 0 || s.BuyShot(w) != 0 || s.Carried(w) != 0 || s.Target(w) != 0 {
		t.Error("a nil Shots uses, buys or carries a shot")
	}
	if s.Sourced(soulshot) || s.Backed(w, true) || s.CarriedOnly(sword) || s.Usable(soulshot) || s.Keeps(soulBeginner) {
		t.Error("a nil Shots sources, backs or keeps a shot")
	}
	s.Sent(botclient.Action{}, t0)
	s.Enabled(botclient.ExAutoSoulShot{TemplateID: soulshot, Enabled: true})
	s.Disabled(soulshot)
}

// TestZeroValue holds a Shots with no world to the same answers: it is built by
// New, but a hook of the kernel may read it before it holds anything.
func TestZeroValue(t *testing.T) {
	s := &Shots{}
	if _, ok := s.Rule(t0); ok || s.Use() != 0 || s.Weapons() != nil {
		t.Error("a Shots with no world matched or holds a weapon")
	}
}
