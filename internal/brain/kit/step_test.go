package kit

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

func TestPasses(t *testing.T) {
	base := StepState{Weapon: "SWORD", HP: 50, MaxHP: 100, MP: 50, MaxMP: 100, TargetHP: 1, TargetMaxHP: 1, Dist: 300, Attackers: 1, InCombat: true}
	with := func(f func(*StepState)) StepState { st := base; f(&st); return st }
	tests := []struct {
		name string
		step botclient.Step
		st   StepState
		want bool
	}{
		{"no gate", botclient.Step{Skill: 1}, base, true},
		{"weapon worn", botclient.Step{Weapons: []string{"BLUNT", "SWORD"}}, base, true},
		{"other weapon", botclient.Step{Weapons: []string{"DAGGER"}}, base, false},
		{"unknown weapon", botclient.Step{Weapons: []string{"SWORD"}}, with(func(s *StepState) { s.Weapon = "" }), false},
		{"shield worn", botclient.Step{Weapons: []string{"SHIELD"}}, with(func(s *StepState) { s.Shield = true }), true},
		{"no shield", botclient.Step{Weapons: []string{"SHIELD"}}, base, false},
		{"unseen target is full", botclient.Step{MinTargetHP: 100}, base, true},
		{"target HP at the bound", botclient.Step{MinTargetHP: 50}, with(func(s *StepState) { s.TargetHP, s.TargetMaxHP = 50, 100 }), true},
		{"target HP under", botclient.Step{MinTargetHP: 50}, with(func(s *StepState) { s.TargetHP, s.TargetMaxHP = 49, 100 }), false},
		{"self HP under", botclient.Step{SelfHPBelow: 60}, base, true},
		{"self HP at", botclient.Step{SelfHPBelow: 50}, base, false},
		{"self HP above", botclient.Step{SelfHPAbove: 40}, base, true},
		{"self HP not above", botclient.Step{SelfHPAbove: 50}, base, false},
		{"MP above", botclient.Step{MPAbove: 30}, base, true},
		{"MP not above", botclient.Step{MPAbove: 50}, base, false},
		{"MP below", botclient.Step{MPBelow: 60}, base, true},
		{"MP not below", botclient.Step{MPBelow: 50}, base, false},
		{"within", botclient.Step{Within: 300}, base, true},
		{"too far", botclient.Step{Within: 299}, base, false},
		{"beyond", botclient.Step{Beyond: 299}, base, true},
		{"not beyond", botclient.Step{Beyond: 300}, base, false},
		{"enough attackers", botclient.Step{Attackers: 1}, base, true},
		{"too few attackers", botclient.Step{Attackers: 2}, base, false},
		{"charges", botclient.Step{Charges: 2}, with(func(s *StepState) { s.Charges = 2 }), true},
		{"too few charges", botclient.Step{Charges: 2}, with(func(s *StepState) { s.Charges = 1 }), false},
		{"charge under max", botclient.Step{ChargeToMax: true}, with(func(s *StepState) { s.Charges, s.MaxCharges = 1, 2 }), true},
		{"charge at max", botclient.Step{ChargeToMax: true}, with(func(s *StepState) { s.Charges, s.MaxCharges = 2, 2 }), false},
		{"idle in combat", botclient.Step{Idle: true}, base, false},
		{"idle out of combat", botclient.Step{Idle: true}, with(func(s *StepState) { s.InCombat = false }), true},
		{"opener on a fresh target", botclient.Step{Opener: true}, with(func(s *StepState) { s.Fresh = true }), true},
		{"opener used", botclient.Step{Opener: true}, base, false},
		{"once, not yet cast", botclient.Step{Skill: 5, Once: true}, with(func(s *StepState) { s.Onced = []int32{6} }), true},
		{"once, cast", botclient.Step{Skill: 5, Once: true}, with(func(s *StepState) { s.Onced = []int32{5} }), false},
		{"spoil, spoilable", botclient.Step{Spoil: true}, with(func(s *StepState) { s.Spoilable = true }), true},
		{"spoil, not spoilable", botclient.Step{Spoil: true}, base, false},
		{"undead, undead target", botclient.Step{Undead: true}, with(func(s *StepState) { s.Undead = true }), true},
		{"undead, other target", botclient.Step{Undead: true}, base, false},
		{"debuff under the floor", botclient.Step{Debuff: true}, with(func(s *StepState) { s.DebuffFloor, s.TargetHP, s.TargetMaxHP = 50, 49, 100 }), false},
		{"debuff above the floor", botclient.Step{Debuff: true}, with(func(s *StepState) { s.DebuffFloor, s.TargetHP, s.TargetMaxHP = 50, 50, 100 }), true},
		{"debuff without a floor", botclient.Step{Debuff: true}, with(func(s *StepState) { s.TargetHP, s.TargetMaxHP = 1, 100 }), true},
		{"debuff on a player", botclient.Step{Debuff: true}, with(func(s *StepState) { s.Player, s.DebuffFloor, s.TargetHP, s.TargetMaxHP = true, 50, 1, 100 }), true},
		{"monster-only skill against a player", botclient.Step{Skill: 5}, with(func(s *StepState) { s.MonsterOnly = []int32{5} }), false},
		{"another monster-only skill", botclient.Step{Skill: 5}, with(func(s *StepState) { s.MonsterOnly = []int32{6} }), true},
	}
	for _, tt := range tests {
		if got := Passes(tt.step, tt.st); got != tt.want {
			t.Errorf("%s: passes = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestPvPStepGates checks the PvP step fields' gates on a monster, a melee
// player and a caster.
func TestPvPStepGates(t *testing.T) {
	monster := StepState{}
	melee := StepState{Player: true, Vs: charmodel.Melee}
	caster := StepState{Player: true, Vs: charmodel.Caster}
	healer := StepState{Player: true, Vs: charmodel.Healer}
	answer := StepState{Player: true, Vs: charmodel.Caster, Interrupt: true}
	tests := []struct {
		name string
		step botclient.Step
		st   StepState
		want bool
	}{
		{"Vs: no monster", botclient.Step{Vs: []charmodel.Archetype{charmodel.Melee}}, monster, false},
		{"Vs: a listed archetype", botclient.Step{Vs: []charmodel.Archetype{charmodel.Melee}}, melee, true},
		{"Vs: another archetype", botclient.Step{Vs: []charmodel.Archetype{charmodel.Melee}}, caster, false},
		{"PvP: no monster", botclient.Step{PvP: true}, monster, false},
		{"PvP: a player", botclient.Step{PvP: true}, melee, true},
		{"Interrupt: not at reuse", botclient.Step{Interrupt: true}, melee, false},
		{"Interrupt: as an answer", botclient.Step{Interrupt: true}, answer, true},
		{"Hold: kept against a caster", botclient.Step{Hold: true}, caster, false},
		{"Hold: kept against a healer", botclient.Step{Hold: true}, healer, false},
		{"Hold: as an answer", botclient.Step{Hold: true}, answer, true},
		{"Hold: at reuse against melee", botclient.Step{Hold: true}, melee, true},
		{"Hold: at reuse against a monster", botclient.Step{Hold: true}, monster, true},
		{"Break: only while breaking off", botclient.Step{Break: true}, melee, false},
		{"Break: breaking off", botclient.Step{Break: true}, StepState{Player: true, Breaking: true}, true},
		{"Peel: only on a peel", botclient.Step{Peel: true}, melee, false},
		{"Peel: on a peel", botclient.Step{Peel: true}, StepState{Player: true, Peel: true}, true},
	}
	for _, tc := range tests {
		if got := Passes(tc.step, tc.st); got != tc.want {
			t.Errorf("%s: passes = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// fillWorld is a world with the bot at 0,0 (HP 40/100, MP 70/100) and, in
// sight, a monster 300 away (HP 25/50) and a player 400 away.
func fillWorld(t *testing.T) *botclient.World {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{}, t0)
	w.Apply(botclient.UserInfo{ObjectID: 1, Name: "bot", HP: 40, MaxHP: 100, MP: 70, MaxMP: 100, RunSpeed: 100, WalkSpeed: 50}, t0)
	w.Apply(botclient.NPCInfo{ObjectID: 2, NPCID: 20001, Pos: botclient.Point{X: 300}, Attackable: true}, t0)
	w.Apply(botclient.StatusUpdate{ObjectID: 2, Set: botclient.StatusHP | botclient.StatusMaxHP, HP: 25, MaxHP: 50}, t0)
	w.Apply(botclient.CharInfo{ObjectID: 3, Name: "foe", Pos: botclient.Point{Y: 400}, ClassID: 10}, t0)
	return w
}

func TestFillStepState(t *testing.T) {
	w := fillWorld(t)
	steps := []botclient.Step{{Skill: 11}, {Skill: 12}}
	tests := []struct {
		name string
		id   int32
		feed StepFeed
		want StepState
	}{
		{
			name: "a monster",
			id:   2,
			feed: StepFeed{Attackers: 2, DebuffFloor: 30, Spoilable: func(id int32, fresh bool) bool { return id == 2 && fresh }},
			want: StepState{HP: 40, MaxHP: 100, MP: 70, MaxMP: 100, TargetHP: 25, TargetMaxHP: 50, Dist: 300, Attackers: 2, DebuffFloor: 30, Fresh: true, Spoilable: true},
		},
		{
			name: "a monster already opened is not fresh",
			id:   2,
			feed: StepFeed{Opened: 2, Spoilable: func(_ int32, fresh bool) bool { return fresh }},
			want: StepState{HP: 40, MaxHP: 100, MP: 70, MaxMP: 100, TargetHP: 25, TargetMaxHP: 50, Dist: 300},
		},
		{
			name: "a monster already clicked is not fresh",
			id:   2,
			feed: StepFeed{Engaged: 2},
			want: StepState{HP: 40, MaxHP: 100, MP: 70, MaxMP: 100, TargetHP: 25, TargetMaxHP: 50, Dist: 300},
		},
		{
			name: "once skills of the target",
			id:   2,
			feed: StepFeed{OnceTarget: 2, OnceSkills: []int32{11}},
			want: StepState{HP: 40, MaxHP: 100, MP: 70, MaxMP: 100, TargetHP: 25, TargetMaxHP: 50, Dist: 300, Fresh: true, Onced: []int32{11}},
		},
		{
			name: "once skills of another target",
			id:   2,
			feed: StepFeed{OnceTarget: 9, OnceSkills: []int32{11}},
			want: StepState{HP: 40, MaxHP: 100, MP: 70, MaxMP: 100, TargetHP: 25, TargetMaxHP: 50, Dist: 300, Fresh: true},
		},
		{
			name: "a player: no spoil, monster-only skills, archetype and peel",
			id:   3,
			feed: StepFeed{
				Spoilable:   func(int32, bool) bool { return true },
				MonsterOnly: func(skill int32) bool { return skill == 12 },
				Archetype:   func(id int32) (charmodel.Archetype, bool) { return charmodel.Caster, id == 3 },
				Peels:       func(id int32, _ time.Time) bool { return id == 3 },
			},
			want: StepState{HP: 40, MaxHP: 100, MP: 70, MaxMP: 100, TargetHP: 1, TargetMaxHP: 1, Dist: 400, Fresh: true, Player: true, MonsterOnly: []int32{12}, Vs: charmodel.Caster, Peel: true},
		},
		{
			name: "a player of an unknown archetype is melee",
			id:   3,
			feed: StepFeed{Archetype: func(int32) (charmodel.Archetype, bool) { return charmodel.Caster, false }},
			want: StepState{HP: 40, MaxHP: 100, MP: 70, MaxMP: 100, TargetHP: 1, TargetMaxHP: 1, Dist: 400, Fresh: true, Player: true},
		},
		{
			name: "a player with no feed",
			id:   3,
			want: StepState{HP: 40, MaxHP: 100, MP: 70, MaxMP: 100, TargetHP: 1, TargetMaxHP: 1, Dist: 400, Fresh: true, Player: true},
		},
		{
			name: "a target out of sight",
			id:   99,
			feed: StepFeed{Spoilable: func(id int32, fresh bool) bool { return id == 99 && fresh }},
			want: StepState{HP: 40, MaxHP: 100, MP: 70, MaxMP: 100, TargetHP: 1, TargetMaxHP: 1, Fresh: true, Spoilable: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FillStepState(w, nil, tt.feed, tt.id, steps, t0)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("state = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestFillStepStateLazyReads(t *testing.T) {
	w := fillWorld(t)
	worn := 0
	feed := StepFeed{Worn: func() (string, bool) { worn++; return "BOW", true }}
	plain := []botclient.Step{{Skill: 11}}
	gated := []botclient.Step{{Skill: 11}, {Skill: 12, Weapons: []string{"BOW"}}}
	if st := FillStepState(w, nil, feed, 2, plain, t0); worn != 0 || st.Weapon != "" || st.Shield {
		t.Errorf("steps with no weapon gate read the worn weapon: %d reads, %+v", worn, st)
	}
	if st := FillStepState(w, nil, feed, 2, gated, t0); worn != 1 || st.Weapon != "BOW" || !st.Shield {
		t.Errorf("a weapon gate: %d reads, weapon %q shield %v, want 1 read, BOW and a shield", worn, st.Weapon, st.Shield)
	}

	reads := 0
	probe := StepFeed{
		MonsterOnly: func(int32) bool { reads++; return false },
		Archetype:   func(int32) (charmodel.Archetype, bool) { reads++; return charmodel.Melee, true },
		Peels:       func(int32, time.Time) bool { reads++; return false },
	}
	FillStepState(w, nil, probe, 2, gated, t0)
	if reads != 0 {
		t.Errorf("against a monster the player reads ran %d times", reads)
	}
	FillStepState(w, nil, probe, 3, gated, t0)
	if reads != 4 { // one per step for MonsterOnly, then Archetype and Peels
		t.Errorf("against a player the player reads ran %d times, want 4", reads)
	}
}
