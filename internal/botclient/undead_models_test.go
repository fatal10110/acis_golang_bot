package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestKillAttackUndead checks that the models never price an undead-only
// step (Step.Undead) as the attack the bot kills with: Might of Heaven
// kills no other monster, so the spot, party and gear models take the next
// step (#978).
func TestKillAttackUndead(t *testing.T) {
	sk := datapack.Skill{Type: "MDAM", Power: 40, HitTime: 4 * time.Second, ReuseDelay: 5 * time.Second, MPConsume: 30}
	for _, tt := range []struct {
		name   string
		undead bool
		want   bool
	}{
		{"undead-only step", true, false},
		{"plain step", false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, ok := killAttack(Step{Skill: skillMightOfHeaven, Undead: tt.undead}, sk); ok != tt.want {
				t.Fatalf("killAttack ok = %v, want %v", ok, tt.want)
			}
		})
	}
}

// TestRefStepUndead checks that the PvP reference row never holds an
// undead-only step: it is never cast at a player (#978).
func TestRefStepUndead(t *testing.T) {
	sk := datapack.Skill{Type: "MDAM", Power: 40, HitTime: 4 * time.Second}
	m := &TravelMap{
		classes: map[int32]datapack.Class{classBishop: {Skills: []datapack.SkillGrant{{ID: skillMightOfHeaven, Level: 1, MinLevel: 40}}}},
		skills:  map[datapack.SkillRef]datapack.Skill{{ID: skillMightOfHeaven, Level: 1}: sk},
	}
	for _, tt := range []struct {
		name   string
		undead bool
		want   bool
	}{
		{"undead-only step", true, false},
		{"plain step", false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, ok := m.refStep(classBishop, Step{Skill: skillMightOfHeaven, Undead: tt.undead}, 40); ok != tt.want {
				t.Fatalf("refStep ok = %v, want %v", ok, tt.want)
			}
		})
	}
}
