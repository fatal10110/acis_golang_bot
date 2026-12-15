package botwire

import (
	"fmt"

	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
)

// AcquirableSkill is one skill level a trainer offers: the next level of a
// skill the bot may learn at its level, and its SP cost.
type AcquirableSkill struct{ ID, Level, Cost int32 }

// AcquireSkillList is a trainer's list of skills the bot may learn now, of
// list type Type (0 the class trainer's).
type AcquireSkillList struct {
	Type   int32
	Skills []AcquirableSkill
}

// SkillRequirement is an item learning a skill level takes: Type 99 marks
// a spellbook.
type SkillRequirement struct{ Type, ItemID, Count int32 }

// AcquireSkillInfo answers RequestAcquireSkillInfo: the SP cost of one
// offered skill level, corrected for the bot, and the items it takes.
type AcquireSkillInfo struct {
	ID, Level, Cost, Type int32
	Requirements          []SkillRequirement
}

// AcquireSkillDone closes the learn window: the trainer has nothing left to
// teach the bot at its level.
type AcquireSkillDone struct{}

func (AcquireSkillList) IsEvent() {}

func (AcquireSkillInfo) IsEvent() {}

func (AcquireSkillDone) IsEvent() {}

// EncodeSkillRequest is RequestAcquireSkillInfo or RequestAcquireSkill
// (opcode op): skill id, level, list type (clientpackets/acquire_skill.go).
func EncodeSkillRequest(op byte, id, level, typ int32) []byte {
	switch op {
	case gameclient.OpcodeRequestAcquireSkillInfo:
		return clientFrame(gameclient.EncodeRequestAcquireSkillInfo, gameclient.RequestAcquireSkillInfo{SkillID: id, Level: level, SkillType: typ})
	case gameclient.OpcodeRequestAcquireSkill:
		return clientFrame(gameclient.EncodeRequestAcquireSkill, gameclient.RequestAcquireSkill{SkillID: id, Level: level, SkillType: typ})
	}
	panic(fmt.Sprintf("botwire: %#02x is not a skill request", op))
}

func acquireSkillListEvent(p gameserver.AcquireSkillList) Event {
	return AcquireSkillList{Type: int32(p.Type), Skills: rowsOf(p.Skills, func(s gameserver.AcquireSkillListEntry) AcquirableSkill {
		return AcquirableSkill{ID: s.ID, Level: s.Level, Cost: s.Cost}
	})}
}

func acquireSkillInfoEvent(p gameserver.AcquireSkillInfo) Event {
	return AcquireSkillInfo{ID: p.ID, Level: p.Level, Cost: p.SPCost, Type: p.Mode, Requirements: rowsOrNil(p.Requirements, func(r gameserver.SkillRequirement) SkillRequirement {
		return SkillRequirement{Type: r.Type, ItemID: r.ItemID, Count: r.Count}
	})}
}
