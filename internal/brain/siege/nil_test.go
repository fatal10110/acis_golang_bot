package siege

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilReceivers calls each exported method of Siege on a nil receiver, with the zero value of every
// argument: none panics. The answers a caller reads are the off answers of docs/new-brain.md section 1
// ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var s *Siege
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
					t.Errorf("%s on a nil Siege panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if s.FieldHolds(botclient.Point{}, t0) || s.FieldSeen(botclient.Point{}, t0) || s.SameField(foeID, t0) || s.SiegeAlly(foeID) ||
		s.SiegeFoe(foeID, t0) || s.Blocks(botclient.Point{}, t0) || s.Area(botclient.Point{}, botclient.Point{X: 1}, t0) != nil {
		t.Error("a nil Siege answers as one that is on")
	}
	if a, ok := s.LeaveRule(t0); ok || a.Kind() != 0 {
		t.Errorf("LeaveRule of a nil Siege = %v %v, want no match", a.Kind(), ok)
	}
	if _, ok := s.Rule(t0); ok {
		t.Error("Rule of a nil Siege matches")
	}
	if _, ok := s.FightRule(t0); ok {
		t.Error("FightRule of a nil Siege matches")
	}
	if !s.Wake(botclient.UserInfo{}, t0).IsZero() {
		t.Error("a nil Siege asks for a reaction")
	}
}

// TestBuiltWithNothing: a Siege built over no world, persona or configuration, as a set whose
// always part built it before anything it reads exists, matches no rule and holds no ground.
func TestBuiltWithNothing(t *testing.T) {
	s := New(Deps{})
	if s.FieldHolds(botclient.Point{}, t0) || s.FieldSeen(botclient.Point{}, t0) || s.SameField(foeID, t0) || s.SiegeAlly(foeID) || s.SiegeFoe(foeID, t0) {
		t.Error("a Siege with no world holds a battlefield")
	}
	s.CombatZone(true, t0)
	s.Died()
	s.Teleported()
	for _, ev := range []botclient.Event{botclient.UserInfo{}, list(1, false, 0), botclient.SystemMessage{ID: botclient.MsgEnteredCombatZone}} {
		if !s.Wake(ev, t0).IsZero() {
			t.Errorf("Wake(%T) of a Siege with no world asks for a reaction", ev)
		}
	}
	if _, ok := s.LeaveRule(t0); ok {
		t.Error("LeaveRule matches with no world")
	}
	if _, ok := s.Rule(t0); ok {
		t.Error("Rule matches with no world")
	}
	if _, ok := s.FightRule(t0); ok {
		t.Error("FightRule matches with no world")
	}
}
