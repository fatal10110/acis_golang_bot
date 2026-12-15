package botwire

// Combat events, made from the shared module's packets, and capFor, which
// bounds what a count off the wire allocates in the decoders the bot still
// owns.

import (
	"errors"
	"time"

	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// Attack hit flags (model/actor/attack/controller.go).
const (
	HitSoulshot uint8 = 0x10
	HitCritical uint8 = 0x20
	HitShield   uint8 = 0x40
	HitMiss     uint8 = 0x80
)

// AttackHit is one target of a swing.
type AttackHit struct {
	TargetID, Damage int32
	Flags            uint8
}

// Missed reports whether the target evaded the hit.
func (h AttackHit) Missed() bool { return h.Flags&HitMiss != 0 }

// Attack reports a physical attack: AttackerID, standing at Pos, swings at
// one target or, with a pole, at several.
type Attack struct {
	AttackerID int32
	Pos        Point
	Hits       []AttackHit
}

// MagicSkillUse reports a cast starting: CasterID casts SkillID at TargetID
// for HitTime, and the skill is reused Reuse after the cast starts.
type MagicSkillUse struct {
	CasterID, TargetID   int32
	SkillID, Level       int32
	HitTime, Reuse       time.Duration
	CasterPos, TargetPos Point
}

// MagicSkillLaunched reports a cast landing on Targets.
type MagicSkillLaunched struct {
	CasterID       int32
	SkillID, Level int32
	Targets        []int32
}

// KnownSkill is one skill of the character's skill window.
type KnownSkill struct {
	ID, Level         int32
	Passive, Disabled bool
}

// SkillList is the character's whole skill set, sent on world entry and on
// every change.
type SkillList struct{ Skills []KnownSkill }

// SkillTimer is one skill whose reuse is still running.
type SkillTimer struct {
	SkillID, Level   int32
	Reuse, Remaining time.Duration
}

// SkillCoolTime lists the character's running skill reuse timers.
type SkillCoolTime struct{ Timers []SkillTimer }

// RelationChanged reports another player's PvP flag or karma changing. It
// is the only packet that tells observers about it: the server resends
// UserInfo to the player alone (player/character_pvpflag.go).
type RelationChanged struct {
	ObjectID int32
	// Relation is the player's relation bits as the bot sees them
	// (serverpackets/relationchanged.go, network/relations.go relationTo):
	// RelationMutualWar while both clans declared war on each other, the
	// siege bits while the player takes part in a siege.
	Relation int32
	// AutoAttackable is set when the bot may attack the player without
	// force (Character.AttackableWithoutForceBy): flagged, with karma, in a
	// PvP zone or arena with the bot, or in its duel.
	AutoAttackable bool
	Karma          int32
	PvPFlag        uint8
}

// Relation bits of RelationChanged (serverpackets/relationchanged.go). The
// server sets RelationOneSidedWar with RelationMutualWar at mutual war
// (network/relations.go relationTo), so a mutual war reads 0x18000.
const (
	RelationMutualWar   int32 = 0x8000
	RelationOneSidedWar int32 = 0x10000
)

// The siege bits of RelationChanged (serverpackets/relationchanged.go,
// network/relations.go relationTo): a player with a siege state shows
// RelationInSiege, RelationAttacker on the attacking side, and
// RelationAlly to an observer of the same siege state or RelationEnemy to
// any other, a non-participant included (docs/pvp/siege.md). The server
// resends them only when the player's own state changes, not the
// observer's, so a side read from RelationAttacker stays right where
// RelationAlly and RelationEnemy may lag.
const (
	RelationInSiege  int32 = 0x200
	RelationAttacker int32 = 0x400
	RelationAlly     int32 = 0x800
	RelationEnemy    int32 = 0x1000
)

// MutualWar reports whether the player's clan and the bot's are at war
// with each other, neither of them in an academy: the war a kill is a PvP
// kill in (docs/pvp/war.md).
func (e RelationChanged) MutualWar() bool { return e.Relation&RelationMutualWar != 0 }

func (Attack) IsEvent() {}

func (MagicSkillUse) IsEvent() {}

func (MagicSkillLaunched) IsEvent() {}

func (SkillList) IsEvent() {}

func (SkillCoolTime) IsEvent() {}

func (RelationChanged) IsEvent() {}

// capFor is the capacity for n entries of size bytes each that r can still
// hold.
func capFor(r *wire.Reader, n, size int) int {
	return max(min(n, r.Remaining()/size), 0)
}

func autoAttackStartEvent(p gameserver.AutoAttackStart) Event {
	return AutoAttackStart{ObjectID: p.ObjectID}
}

func autoAttackStopEvent(p gameserver.AutoAttackStop) Event {
	return AutoAttackStop{ObjectID: p.ObjectID}
}

// errAttackWithoutHit reports an Attack that is its opcode alone. The shared
// decoder reads it as an attack with no hit; the brain reads Hits[0] of every
// Attack, so the reader refuses it.
var errAttackWithoutHit = errors.New("attack without a hit")

func decodeSharedAttack(raw []byte) (Event, error) {
	p, err := gameserver.DecodeAttack(raw)
	if err != nil {
		return nil, err
	}
	if len(p.Hits) == 0 {
		return nil, errAttackWithoutHit
	}
	a := Attack{AttackerID: p.AttackerID, Pos: point(p.At), Hits: make([]AttackHit, len(p.Hits))}
	for i, h := range p.Hits {
		a.Hits[i] = AttackHit{TargetID: h.TargetID, Damage: h.Damage, Flags: h.Flags}
	}
	return a, nil
}

func magicSkillUseEvent(p gameserver.MagicSkillUse) Event {
	return MagicSkillUse{
		CasterID: p.Caster.ObjectID, TargetID: p.Target.ObjectID,
		SkillID: p.SkillID, Level: p.Level,
		HitTime:   time.Duration(p.HitTime) * time.Millisecond,
		Reuse:     time.Duration(p.ReuseDelay) * time.Millisecond,
		CasterPos: point(p.Caster.Location), TargetPos: point(p.Target.Location),
	}
}

func magicSkillLaunchedEvent(p gameserver.MagicSkillLaunched) Event {
	return MagicSkillLaunched{CasterID: p.ObjectID, SkillID: p.SkillID, Level: p.Level, Targets: p.TargetIDs}
}

func magicSkillCanceledEvent(p gameserver.MagicSkillCanceled) Event {
	return MagicSkillCanceled{CasterID: p.ObjectID}
}

func skillListEvent(p gameserver.SkillList) Event {
	l := SkillList{Skills: make([]KnownSkill, len(p.Skills))}
	for i, s := range p.Skills {
		l.Skills[i] = KnownSkill{ID: s.ID, Level: s.Level, Passive: s.Passive, Disabled: s.Disabled}
	}
	return l
}

func skillCoolTimeEvent(p gameserver.SkillCoolTime) Event {
	c := SkillCoolTime{Timers: make([]SkillTimer, len(p.Entries))}
	for i, e := range p.Entries {
		c.Timers[i] = SkillTimer{
			SkillID: e.SkillID, Level: e.Level,
			Reuse:     time.Duration(e.ReuseSeconds) * time.Second,
			Remaining: time.Duration(e.RemainingSeconds) * time.Second,
		}
	}
	return c
}

func relationChangedEvent(p gameserver.RelationChanged) Event {
	return RelationChanged{
		ObjectID: p.ObjectID, Relation: p.Relation, AutoAttackable: p.IsAutoAttackable,
		Karma: p.Karma, PvPFlag: uint8(p.PvPFlag),
	}
}
