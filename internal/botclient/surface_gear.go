package botclient

import (
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// What the new brain's gear package takes from kept code that stays unexported
// here (docs/new-brain.md section 6, #1332, #1161): the gear slot and the body
// part masks of the paperdoll, the pieces and skills of an armor set, the
// Expertise levels and the attack a rotation step kills with. Aliases, constants
// and accessors, no logic of their own.

// GearSlot is a paperdoll slot the bot keeps gear in (gearSlot). Worn is indexed
// by it: w[SlotBody] is the chest piece.
type GearSlot = gearSlot

// The gear slots, in Worn's index order (gearSlot's constants).
const (
	SlotNone   = slotNone
	SlotWeapon = slotWeapon
	SlotShield = slotShield
	SlotBody   = slotBody
	SlotLegs   = slotLegs
	SlotHead   = slotHead
	SlotGloves = slotGloves
	SlotFeet   = slotFeet
	SlotNeck   = slotNeck
	SlotEar    = slotEar
	SlotFinger = slotFinger
	// SlotCount is the number of slots: the length of Worn.
	SlotCount = slotCount
)

// The body part masks the gear plan tells apart (model/item/item.go Slot).
const (
	PartLHand     = partLHand
	PartLRHand    = partLRHand
	PartFullArmor = partFullArmor
)

// SlotOf is the gear slot of body part mask part (slotOf): SlotNone for a part
// no gear fills.
func SlotOf(part int32) GearSlot { return slotOf(part) }

// SetSlots are the slots of a set's pieces but the shield, which the server
// checks to grant the set skill (setSlots).
func SetSlots() []GearSlot { return append([]GearSlot(nil), setSlots[:]...) }

// Pieces is the template of each slot the set names, the body slot its chest and
// the shield slot its shield, 0 where it names none.
func (s armorSet) Pieces() [SlotCount]int32 { return s.pieces }

// Skill is the skill the set grants complete, ShieldSkill the one it grants
// with its shield worn too (0 for none).
func (s armorSet) Skill() int32 { return s.skill }

// ShieldSkill is the skill the set grants with its shield worn too, 0 for none.
func (s armorSet) ShieldSkill() int32 { return s.shieldSkill }

// ExpertiseLevels are the levels at which a character gets each Expertise
// level, D (1) to S (5) (expertiseLevels).
func ExpertiseLevels() [5]int32 { return expertiseLevels }

// KillAttack is skill sk of rotation step st as the attack the bot kills with
// (killAttack): not ok for a sustain step, an undead-only one, or a skill that
// deals its target no damage.
func KillAttack(st Step, sk datapack.Skill) (charmodel.Attack, bool) { return killAttack(st, sk) }
