package botclient

import "testing"

// TestGearSurface holds the exported slots and part masks to the ones the
// present brain indexes Worn by, and the set accessors to the fields indexSets
// fills.
func TestGearSurface(t *testing.T) {
	for part, want := range map[int32]GearSlot{
		PartLRHand: SlotWeapon, PartLHand: SlotShield, PartFullArmor: SlotBody, 0x0800: SlotLegs, 0x0040: SlotHead,
		0x0200: SlotGloves, 0x1000: SlotFeet, 0x0008: SlotNeck, 0x0006: SlotEar, 0x0030: SlotFinger, 0x7777: SlotNone,
	} {
		if got := SlotOf(part); got != want {
			t.Errorf("SlotOf(%#x) = %d, want %d", part, got, want)
		}
	}
	if int(SlotCount) != len(Worn{}) {
		t.Errorf("SlotCount = %d, Worn holds %d", SlotCount, len(Worn{}))
	}
	if got := SetSlots(); len(got) != 5 || got[0] != SlotBody || got[4] != SlotFeet {
		t.Errorf("SetSlots = %v", got)
	}
	s := armorSet{skill: 3, shieldSkill: 4}
	s.pieces[slotBody] = 9
	if s.Pieces()[SlotBody] != 9 || s.Skill() != 3 || s.ShieldSkill() != 4 {
		t.Errorf("armorSet accessors: %v %d %d", s.Pieces(), s.Skill(), s.ShieldSkill())
	}
	if got := ExpertiseLevels(); got[0] != 20 || got[4] != 76 {
		t.Errorf("ExpertiseLevels = %v", got)
	}
}
