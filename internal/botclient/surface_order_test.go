package botclient

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestOrderMoves checks the moves a per-monster order is chosen from: the
// attack steps and filler the model plays, by pass, openers marked, only the
// other attacks leading, each with its index in the row.
func TestOrderMoves(t *testing.T) {
	const unknown = 99
	skill := func(id int32) (datapack.Skill, bool) { return datapack.Skill{ID: id}, id != unknown }
	rot := []Step{
		{Skill: 1, Target: TargetSelf, SelfHPBelow: 30},
		{Skill: 2, Target: TargetSelf, Filler: true},
		{Skill: 3, Opener: true},
		{Skill: 4, Weapons: []string{"BOW"}},
		{Skill: 5, Weapons: []string{"SHIELD"}},
		{Skill: 6, MinTargetHP: 50, MPAbove: 1, MPBelow: 2, Charges: 3, ChargeToMax: true},
		{Skill: unknown},
		{Skill: 7, Target: TargetSelf},
		{Skill: 8, Filler: true},
	}
	moves, at := OrderMoves(rot, "BOW", false, false, skill)
	if want := []int{2, 3, 5, 1, 8}; !slices.Equal(at, want) {
		t.Fatalf("at %v, want %v", at, want)
	}
	for i, m := range moves {
		s := rot[at[i]]
		if m.ID != s.Skill || m.Skill.ID != s.Skill || m.Opener != s.Opener || m.Leads != (i == 1 || i == 2) ||
			m.MinTargetHP != s.MinTargetHP || m.MPAbove != s.MPAbove || m.MPBelow != s.MPBelow ||
			m.Charges != s.Charges || m.ChargeToMax != s.ChargeToMax {
			t.Errorf("move %d = %+v of step %+v", i, m, s)
		}
	}
	if _, at := OrderMoves(rot, "DAGGER", true, false, skill); !slices.Equal(at, []int{2, 4, 5, 1, 8}) {
		t.Errorf("with a dagger and a shield at %v, want [2 4 5 1 8]", at)
	}
	// Every gate the model does not play leaves its step out.
	for name, s := range map[string]Step{
		"self HP below": {SelfHPBelow: 1}, "self HP above": {SelfHPAbove: 1}, "within": {Within: 1},
		"beyond": {Beyond: 1}, "attackers": {Attackers: 2}, "idle": {Idle: true}, "spoil": {Spoil: true},
		"once": {Once: true}, "undead": {Undead: true}, "debuff": {Debuff: true}, "vs": {Vs: make([]charmodel.Archetype, 1)},
		"pvp": {PvP: true}, "interrupt": {Interrupt: true}, "hold": {Hold: true}, "break": {Break: true},
		"peel": {Peel: true}, "sighted": {Sighted: true}, "other attacker": {Target: TargetOtherAttacker},
		"leader's target": {Target: TargetLeaderTarget},
	} {
		s.Skill = 1
		if moves, _ := OrderMoves([]Step{s}, "BOW", true, false, skill); len(moves) != 0 {
			t.Errorf("%s: a move of the step", name)
		}
	}
}

// TestOrderedRow checks the classes whose order is chosen per monster.
func TestOrderedRow(t *testing.T) {
	for class, want := range map[int32]bool{7: true, 22: true, 35: true, 48: true, 114: true, 0: false, 8: false, 47: false} {
		if got := OrderedRow(class); got != want {
			t.Errorf("OrderedRow(%d) = %v, want %v", class, got, want)
		}
	}
}
