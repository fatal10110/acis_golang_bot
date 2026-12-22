package deathpenalty

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
)

// TestRule checks rule "recover": the scroll of the bot's band is read while it
// has a penalty level, out of combat, standing, with no cast and no attacker.
func TestRule(t *testing.T) {
	noGrade, gradeD := scroll(0x30000011, recoveryNoGrade, 2), scroll(0x30000012, recoveryD, 1)
	tests := []struct {
		name  string
		dp    int32
		items []botclient.Item
		setup func(r *rig)
		want  int32 // object of the scroll read, 0 for none
	}{
		{name: "reads its band's scroll", dp: 2, items: []botclient.Item{gradeD, noGrade}, want: noGrade.ObjectID},
		{name: "no death penalty", items: []botclient.Item{noGrade}},
		{name: "only another band's scroll", dp: 1, items: []botclient.Item{gradeD}},
		{name: "none carried", dp: 1},
		{name: "an empty stack", dp: 1, items: []botclient.Item{scroll(0x30000011, recoveryNoGrade, 0)}},
		{name: "in combat", dp: 1, items: []botclient.Item{noGrade}, setup: func(r *rig) { r.w.Self.InCombat = true }},
		{name: "sitting", dp: 1, items: []botclient.Item{noGrade}, setup: func(r *rig) { r.w.Self.Sitting = true }},
		{name: "dead", dp: 1, items: []botclient.Item{noGrade}, setup: func(r *rig) { r.w.Self.Dead = true }},
		{
			name: "attacked", dp: 1, items: []botclient.Item{noGrade},
			setup: func(r *rig) {
				r.w.Apply(botclient.NPCInfo{ObjectID: mobID, NPCID: 20001, Attackable: true, Pos: botclient.Point{X: 30}}, t0)
				r.w.Apply(botclient.Attack{AttackerID: mobID, Pos: botclient.Point{X: 30}, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}, at(time.Minute))
			},
		},
		{
			name: "the persona keeps its penalty", dp: 1, items: []botclient.Item{noGrade},
			setup: func(r *rig) { r.persona.Recover.LiftDeathPenalty = false },
		},
		{
			name: "the feature is not in its set", dp: 1, items: []botclient.Item{noGrade},
			setup: func(r *rig) { r.persona.Features = 1 << botclient.FeatureShop },
		},
		{
			name: "level 20 reads grade D", dp: 1, items: []botclient.Item{noGrade, gradeD},
			setup: func(r *rig) { r.w.Self.Level = 20 }, want: gradeD.ObjectID,
		},
		{name: "combat off", dp: 1, items: []botclient.Item{noGrade}, setup: func(r *rig) { r.c = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.penalty(tt.dp)
			r.carry(tt.items...)
			if tt.setup != nil {
				tt.setup(r)
			}
			r.rebuild()
			a, ok := r.d.Rule(at(time.Minute))
			if (tt.want != 0) != ok {
				t.Fatalf("Rule = %v, want a read: %v", ok, tt.want != 0)
			}
			if !ok {
				return
			}
			if a.Kind() != botclient.ActUseItem || !reflect.DeepEqual(a.Payload(), botwire.EncodeUseItem(tt.want)) {
				t.Fatalf("action %d payload %v, want a UseItem of %#x", a.Kind(), a.Payload(), tt.want)
			}
		})
	}
}

// TestRuleCasting: no scroll is read while a cast of the bot's own runs.
func TestRuleCasting(t *testing.T) {
	r := newRig(t)
	r.penalty(1)
	r.carry(scroll(0x30000011, recoveryNoGrade, 1))
	r.w.Apply(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: 1204, Level: 1, HitTime: 2 * time.Second}, at(time.Minute))
	if !r.w.Self.Casting(at(time.Minute + time.Second)) {
		t.Fatal("the cast does not run in this world")
	}
	if _, ok := r.d.Rule(at(time.Minute + time.Second)); ok {
		t.Error("a scroll is read in the bot's own cast")
	}
}

// TestRuleReuse: one UseItem goes out per recoveryReuse, the record of the last
// use being combat's (its sent hook), and none after combat's was told of none.
func TestRuleReuse(t *testing.T) {
	r := newRig(t)
	r.penalty(3)
	r.carry(scroll(0x30000011, recoveryNoGrade, 3))
	a, ok := r.d.Rule(at(0))
	if !ok {
		t.Fatal("no first read")
	}
	r.c.ItemSent(a, at(0))
	for _, tt := range []struct {
		after time.Duration
		want  bool
	}{{time.Second, false}, {recoveryReuse - time.Millisecond, false}, {recoveryReuse, true}} {
		if _, ok := r.d.Rule(at(tt.after)); ok != tt.want {
			t.Errorf("Rule %v after the read = %v, want %v", tt.after, ok, tt.want)
		}
	}
}

// TestWants checks the supplies tier's purchase: one scroll of the band a
// penalty level, less those carried, when a merchant sells it.
func TestWants(t *testing.T) {
	tests := []struct {
		name  string
		dp    int32
		level int32
		items []botclient.Item
		edit  func(r *rig)
		want  []usemeter.Row
	}{
		{name: "one per level", dp: 3, level: 10, want: []usemeter.Row{{Item: recoveryNoGrade, Count: 3}}},
		{
			name: "less those carried", dp: 3, level: 10, items: []botclient.Item{scroll(0x30000031, recoveryNoGrade, 2)},
			want: []usemeter.Row{{Item: recoveryNoGrade, Count: 1}},
		},
		{name: "enough carried", dp: 2, level: 10, items: []botclient.Item{scroll(0x30000031, recoveryNoGrade, 2)}},
		{name: "no penalty", level: 10},
		{name: "not sold: its band is another", dp: 1, level: 25},
		{name: "the persona keeps its penalty", dp: 1, level: 10, edit: func(r *rig) { r.persona.Recover.LiftDeathPenalty = false }},
		{name: "no travel map", dp: 1, level: 10, edit: func(r *rig) { r.tm = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.w.Self.Level = tt.level
			r.penalty(tt.dp)
			r.carry(tt.items...)
			if tt.edit != nil {
				tt.edit(r)
			}
			r.rebuild()
			if got := r.d.Wants(); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Wants = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestTrip checks the death penalty's supply trip (#491): a bot with a penalty
// and no scroll of its band goes home when the town its trip starts at sells
// one its adena past the supplies floor pays; not with the scroll carried, nor
// when it cannot buy one, nor when its persona keeps the penalty.
func TestTrip(t *testing.T) {
	tests := []struct {
		name  string
		dp    int32
		past  int64 // adena past the supplies floor
		items []botclient.Item
		edit  func(r *rig)
		want  bool
	}{
		{name: "penalty, no scroll, adena pays one", dp: 1, past: int64(recoveryPrice), want: true},
		{name: "no penalty", past: int64(recoveryPrice)},
		{name: "carries its band's scroll", dp: 2, past: int64(recoveryPrice), items: []botclient.Item{scroll(0x30000031, recoveryNoGrade, 1)}},
		{name: "carries another band's scroll", dp: 1, past: int64(recoveryPrice), items: []botclient.Item{scroll(0x30000032, recoveryD, 1)}, want: true},
		{name: "adena short of one", dp: 1, past: int64(recoveryPrice) - 1},
		{name: "sold only in a town the trip does not reach", dp: 1, past: int64(recoveryPrice), edit: func(r *rig) { r.start = &botclient.Point{X: 90000} }},
		{name: "no town to start from", dp: 1, past: int64(recoveryPrice), edit: func(r *rig) { r.start = nil }},
		{name: "trip off", dp: 1, past: int64(recoveryPrice), edit: func(r *rig) { r.rebuildNoTrip() }},
		{name: "not sold: its band is another", dp: 1, past: int64(recoveryPrice), edit: func(r *rig) { r.w.Self.Level = 25 }},
		{name: "the persona keeps its penalty", dp: 1, past: int64(recoveryPrice), edit: func(r *rig) { r.persona.Recover.LiftDeathPenalty = false }},
		{name: "no shop in its set", dp: 1, past: int64(recoveryPrice), edit: func(r *rig) { r.persona.Features &^= 1 << botclient.FeatureShop }},
		{name: "no shop feature to set the floor", dp: 1, past: int64(recoveryPrice), edit: func(r *rig) { r.noFloor = true }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.penalty(tt.dp)
			r.carry(append([]botclient.Item{adenaStack(int32(floor + tt.past))}, tt.items...)...)
			if tt.edit != nil {
				tt.edit(r)
			}
			r.rebuild()
			if got := r.d.Trip(); got != tt.want {
				t.Fatalf("Trip = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestKeeps: the scroll of the bot's band is kept while it lifts its penalty,
// one of another band never.
func TestKeeps(t *testing.T) {
	r := newRig(t)
	for _, tt := range []struct {
		name  string
		lifts bool
		level int32
		id    int32
		want  bool
	}{
		{"its band", true, 10, recoveryNoGrade, true},
		{"another band", true, 10, recoveryD, false},
		{"its level's band", true, 20, recoveryD, true},
		{"the persona keeps its penalty", false, 10, recoveryNoGrade, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r.persona.Recover.LiftDeathPenalty, r.w.Self.Level = tt.lifts, tt.level
			if got := r.d.Keeps(tt.id); got != tt.want {
				t.Fatalf("Keeps(%d) = %v, want %v", tt.id, got, tt.want)
			}
		})
	}
}
