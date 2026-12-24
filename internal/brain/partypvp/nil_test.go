package partypvp

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilReceivers calls each exported method of PartyPvP on a nil receiver, with the
// zero value of every argument: none panics. The answers a caller reads are the off
// answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var p *PartyPvP
	v := reflect.ValueOf(p)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s on a nil PartyPvP panicked: %v", name, r)
				}
			}()
			if m.Type().IsVariadic() {
				m.CallSlice(args)
				return
			}
			m.Call(args)
		}()
	}
	if p.PartyFight(t0) || p.Strike(foe1, knID, t0) || p.HealSeen(foe1, 1, 1, []int32{foe2}, t0) || p.SelfHealer() ||
		p.Peels(foe1, t0) || p.PartyFoe(t0) != 0 || p.Sleeps(sleepSkill) {
		t.Error("a nil PartyPvP answers as a party PvP that is on")
	}
	if a, ok := p.FightRule(t0); ok || a.Kind() != 0 {
		t.Errorf("FightRule of a nil PartyPvP = %v %v, want no match", a.Kind(), ok)
	}
	if a, ok := p.BuffRule(t0); ok || a.Kind() != 0 {
		t.Errorf("BuffRule of a nil PartyPvP = %v %v, want no match", a.Kind(), ok)
	}
	if a, ok := p.PartySleep(foe1, []botclient.Step{{Skill: sleepSkill}}, false, t0); ok || a.Kind() != 0 {
		t.Errorf("PartySleep of a nil PartyPvP = %v %v, want none", a.Kind(), ok)
	}
}

// TestBuiltWithNothing: a PartyPvP built over no world, as a set that names the feature
// without what it reads would build it, answers as one that is off.
func TestBuiltWithNothing(t *testing.T) {
	p := New(Deps{})
	if p.PartyFight(t0) || p.Strike(foe1, knID, t0) || p.SelfHealer() || p.Peels(foe1, t0) || p.PartyFoe(t0) != 0 || p.Sleeps(sleepSkill) {
		t.Error("a PartyPvP with no world answers as one that is on")
	}
	if _, ok := p.FightRule(t0); ok {
		t.Error("FightRule matches with no world")
	}
	if _, ok := p.BuffRule(t0); ok {
		t.Error("BuffRule matches with no world")
	}
	p.Forget(foe1)
	p.ForgetPet(foe1)
	p.ForgetAll()
}

// TestOffNeighbours: a party PvP over a combat, pvp, orders, party buffer and buffs that are
// off (nil) decides nothing and never panics: no enemy can be fought without combat.
func TestOffNeighbours(t *testing.T) {
	r := newRig(t, 10, botclient.ClassKit{Rotation: []botclient.Step{{Skill: nukeSkill}}})
	p := New(Deps{World: r.w, Persona: r.persona})
	for _, now := range []int{0, 1} {
		at := at(0)
		if now == 1 {
			r.hit(foe1, knID, at)
		}
		if p.PartyFoe(at) != 0 || p.HealSeen(foe1, 1, 1, []int32{foe2}, at) {
			t.Error("a party PvP with no combat or pvp names an enemy")
		}
		if _, ok := p.FightRule(at); ok {
			t.Error("FightRule matches with no combat")
		}
		if _, ok := p.BuffRule(at); ok {
			t.Error("BuffRule matches with no combat")
		}
	}
}
