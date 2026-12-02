package botclient

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// finisherMap is a travel map whose template 20001 has 1000 HP and 100
// M.Def, Blaze (power 20, 20 MP) and Wind Strike (power 10, 10 MP) magic
// nukes: at the bot's 100 M.Atk Wind Strike deals 91 (it kills 82 HP left
// with the 1.1 margin, not 83) and Blaze 182.
func finisherMap() *TravelMap {
	return &TravelMap{
		monsters: map[int32]charmodel.Profile{20001: {MaxHP: 1000, MDef: 100}},
		skills: map[datapack.SkillRef]datapack.Skill{
			{ID: skillBlaze, Level: 1}:      {Type: "MDAM", Power: 20, Magic: true, MPConsume: 20},
			{ID: skillWindStrike, Level: 1}: {Type: "MDAM", Power: 10, Magic: true, MPConsume: 10},
		},
	}
}

// TestFightFinisher checks the attack pass casts the cheapest ready magic
// attack that kills the monster by the model with the persona's margin, and
// keeps the rotation order (Blaze before Wind Strike) otherwise and on a
// player (#979).
func TestFightFinisher(t *testing.T) {
	for _, tt := range []struct {
		name  string
		hp    int32 // of 1000; 0 unseen
		setup func(b *Brain)
		want  int32
	}{
		{"8% left, Wind Strike kills", 80, nil, skillWindStrike},
		{"80% left, rotation order", 800, nil, skillBlaze},
		{"margin boundary, kills", 82, nil, skillWindStrike},
		{"margin boundary, short", 83, nil, skillBlaze},
		{"only Blaze kills", 150, nil, skillBlaze},
		{"Wind Strike cooling", 80, func(b *Brain) { b.world.skillReady[skillWindStrike] = at(time.Minute) }, skillBlaze},
		{"hp unseen counts as full", 0, nil, skillBlaze},
		{"no travel map", 80, func(b *Brain) { b.cfg.Travel = nil }, skillBlaze},
		{"no template", 80, func(b *Brain) { b.cfg.Travel.monsters = nil }, skillBlaze},
		{"no M.Atk reported", 80, func(b *Brain) { b.world.Self.MAtk = 0 }, skillBlaze},
		{"margin off", 80, func(b *Brain) { b.persona.FinisherMargin = 0 }, skillBlaze},
		{"wider margin", 80, func(b *Brain) { b.persona.FinisherMargin = 1.2 }, skillBlaze},
		{"player at 8%", 80, func(b *Brain) { b.world.Objects[npcID].Kind = KindPlayer }, skillBlaze},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rot := []Step{{Skill: skillBlaze}, {Skill: skillWindStrike}}
			b := kitBrain(t, ClassKit{Rotation: rot, Melee: MeleeUnderReserve}, 80, skillBlaze, skillWindStrike)
			b.cfg.Travel = finisherMap()
			b.world.Self.MAtk = 100
			if tt.hp > 0 {
				b.world.Objects[npcID].HP, b.world.Objects[npcID].MaxHP = tt.hp, 1000
			}
			if tt.setup != nil {
				tt.setup(b)
			}
			if a := b.fight(npcID, at(time.Second)); a.kind != actCast || a.skill != tt.want || a.object != npcID {
				t.Errorf("fight = kind %d skill %d object %d, want a cast of %d on the target", a.kind, a.skill, a.object, tt.want)
			}
		})
	}
}

// TestFightDebuffFloor checks a Debuff step (Curse: Poison's opener) is not
// cast on a monster under the persona's DebuffFloor HP percent, and is at
// or above it, on one whose HP the bot has not seen, on a player, and with
// the floor off (#979).
func TestFightDebuffFloor(t *testing.T) {
	for _, tt := range []struct {
		name   string
		hp     int32 // of 100; 0 unseen
		floor  int
		player bool
		want   int32
	}{
		{"30% left", 30, 50, false, skillWindStrike},
		{"60% left", 60, 50, false, skillCursePoison},
		{"at the floor", 50, 50, false, skillCursePoison},
		{"hp unseen", 0, 50, false, skillCursePoison},
		{"floor off", 30, 0, false, skillCursePoison},
		{"player at 30%", 30, 50, true, skillCursePoison},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rot := []Step{{Skill: skillCursePoison, Opener: true, MPAbove: 60, Debuff: true}, {Skill: skillWindStrike}}
			b := kitBrain(t, ClassKit{Rotation: rot, Melee: MeleeUnderReserve}, 80, skillCursePoison, skillWindStrike)
			b.persona.DebuffFloor = tt.floor
			if tt.hp > 0 {
				b.world.Objects[npcID].HP, b.world.Objects[npcID].MaxHP = tt.hp, 100
			}
			if tt.player {
				// A flagged player: the PvP layer drops a debuff only on a
				// clean one (pkSteps).
				b.world.Objects[npcID].Kind, b.world.Objects[npcID].PvPFlag = KindPlayer, 1
			}
			if a := b.fight(npcID, at(time.Second)); a.kind != actCast || a.skill != tt.want || a.object != npcID {
				t.Errorf("fight = kind %d skill %d object %d, want a cast of %d on the target", a.kind, a.skill, a.object, tt.want)
			}
		})
	}
}

// TestDebuffRowsShipped checks every shipped monster row of Wind Shackle,
// Curse: Poison and Surrender To Fire carries the debuff floor (#979); the
// PvP rows (Vs) fight players, whom the floor never holds.
func TestDebuffRowsShipped(t *testing.T) {
	debuffs := []int32{skillWindShackle, skillCursePoison, skillSurrenderToFire}
	n := 0
	for _, table := range shippedKits {
		for class, kit := range table {
			for _, s := range kit.Rotation {
				if !slices.Contains(debuffs, s.Skill) || len(s.Vs) > 0 {
					continue
				}
				n++
				if !s.Debuff {
					t.Errorf("class %d: step %d is not Debuff", class, s.Skill)
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("no shipped debuff row found")
	}
}
