package botwire

import (
	"time"

	"github.com/fatal10110/acis_golang/shared/network/wireconst"

	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
)

// The summon types the pet packets carry (model/actor/summon
// live_accessors.go SummonType): a servitor, or a pet.
const (
	SummonServitor int32 = wireconst.SummonTypeServitor
	SummonPet      int32 = wireconst.SummonTypePet
)

// PetInfo opens or refreshes the window of the bot's own summon: everything
// the brain keeps of it. The server sends it to the owner alone; other
// players see the summon as an NPCInfo.
type PetInfo struct {
	SummonType int32
	ObjectID   int32
	// TemplateID is the summon's NPC template id (the wire's less
	// npcTemplateOffset, which PetInfo adds as NPCInfo does).
	TemplateID      int32
	Pos             Point
	PAtkSpd         int32
	CollisionRadius float64
	InCombat, Dead  bool
	CurHP, MaxHP    int32
	CurMP, MaxMP    int32
	Level           int32
	PAtk, PDef      int32
	MAtk, MDef      int32
	AbnormalMask    int32
	// MoveSpeed is its move speed in world units per second, the speed it
	// walks every MoveToLocation at (summon/formula.go MoveSpeed: a summon
	// always runs).
	MoveSpeed int32
}

// PetStatusUpdate refreshes the bot's own summon after its status changed.
type PetStatusUpdate struct {
	SummonType   int32
	ObjectID     int32
	Pos          Point
	CurHP, MaxHP int32
	CurMP, MaxMP int32
	Level        int32
}

// PetDelete removes the bot's own summon. The server sends it when the
// summon leaves the world (unsummoned, expired, its corpse decayed), never
// when it dies.
type PetDelete struct{ SummonType, ObjectID int32 }

// SetSummonRemainTime is a servitor's lifetime bar: its whole lifetime and
// what remains of it.
type SetSummonRemainTime struct{ Total, Remaining time.Duration }

// PetStatusShow toggles the summon's action window; the brain keeps nothing
// of it.
type PetStatusShow struct{ SummonType int32 }

func (PetInfo) IsEvent()             {}
func (PetStatusUpdate) IsEvent()     {}
func (PetDelete) IsEvent()           {}
func (SetSummonRemainTime) IsEvent() {}
func (PetStatusShow) IsEvent()       {}

func petStatusShowEvent(p gameserver.PetStatusShow) Event {
	return PetStatusShow{SummonType: p.SummonType}
}

func petDeleteEvent(p gameserver.PetDelete) Event {
	return PetDelete{SummonType: p.SummonType, ObjectID: p.ObjectID}
}

func setSummonRemainTimeEvent(p gameserver.SetSummonRemainTime) Event {
	return SetSummonRemainTime{
		Total:     time.Duration(p.Total) * time.Millisecond,
		Remaining: time.Duration(p.Remaining) * time.Millisecond,
	}
}

func petInfoEvent(p gameserver.PetInfo) Event {
	return PetInfo{
		SummonType: p.SummonType, ObjectID: p.ObjectID, TemplateID: p.TemplateID - npcTemplateOffset,
		Pos: point(p.At), PAtkSpd: p.PAtkSpd, CollisionRadius: p.CollisionRadius,
		InCombat: p.InCombat, Dead: p.AlikeDead,
		CurHP: p.CurHP, MaxHP: p.MaxHP, CurMP: p.CurMP, MaxMP: p.MaxMP, Level: p.Level,
		PAtk: p.PAtk, PDef: p.PDef, MAtk: p.MAtk, MDef: p.MDef,
		AbnormalMask: p.AbnormalEffect, MoveSpeed: p.MoveSpeed,
	}
}

func petStatusUpdateEvent(p gameserver.PetStatusUpdate) Event {
	return PetStatusUpdate{
		SummonType: p.SummonType, ObjectID: p.ObjectID, Pos: point(p.At),
		CurHP: p.CurHP, MaxHP: p.MaxHP, CurMP: p.CurMP, MaxMP: p.MaxMP, Level: p.Level,
	}
}
