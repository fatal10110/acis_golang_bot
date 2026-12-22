package servitor

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestNilReceivers calls each exported method of Servitor on a nil receiver,
// with the zero value of every argument: none panics. The answers a caller
// reads are the off answers of docs/new-brain.md section 1 ("A feature that is
// off").
func TestNilReceivers(t *testing.T) {
	var s *Servitor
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
					t.Errorf("%s on a nil Servitor panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}

	if a, ok := s.Order(npcID, t0); ok || a.Kind() != 0 {
		t.Errorf("a nil Servitor orders %v", a.Kind())
	}
	if _, ok := s.Stop(t0); ok {
		t.Error("a nil Servitor stops")
	}
	if s.Leading(npcID, t0) || s.UpkeepBlocks() || s.FreshPull(npcID, t0) {
		t.Error("a nil Servitor leads or blocks")
	}
	if _, ok := s.RuleServitor(t0); ok {
		t.Error("a nil Servitor guards")
	}
	if _, ok := s.RuleSummon(t0); ok {
		t.Error("a nil Servitor summons")
	}
	if _, ok := s.Buff(t0); ok {
		t.Error("a nil Servitor buffs")
	}
	if _, ok := s.Model(); ok {
		t.Error("a nil Servitor has a model")
	}
	if s.Ready() != (datapack.SkillRef{}) || s.Life(skillSummonKai) != nil {
		t.Error("a nil Servitor has a summon")
	}
}
