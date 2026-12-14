package charmodel

// The shared stat pipeline reads the server's item templates and skill
// definitions; the model is handed the bot's views of the datapack
// (datapack.Item, derived from the server's template, and the bot's own
// skill readers). This file is the one place that turns the views back into
// what the pipeline takes: an item's template here holds only what the model
// judges, its stats, its crystal grade and the stats enchanting it raises.

import (
	"math"
	"strings"
	"sync"

	"github.com/fatal10110/acis_golang/shared/model/item"
	modelskill "github.com/fatal10110/acis_golang/shared/model/skill"
	"github.com/fatal10110/acis_golang/shared/skill/creaturestat"
	"github.com/fatal10110/acis_golang/shared/skill/modbuild"
	"github.com/fatal10110/acis_golang/shared/skill/stat"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// ownID is the id of a skill value the model builds for the shared package:
// the one passive skill a Build's Funcs are handed over as, a landing roll's
// definition, a healSps entry. Nothing reads it as a shipped skill; it must
// not be creaturestat.PlayerExpertiseSkillID, whose level the pipeline reads
// as the player's grade.
const ownID modelskill.ID = 1

// unenchanted is the instance of every +0 item worn; nothing writes it.
var unenchanted = &item.Instance{}

// instanceAt is the instance of an item worn at enchant level enchant, which
// the pipeline's enchant functions read the level from.
func instanceAt(enchant int) *item.Instance {
	if enchant <= 0 {
		return unenchanted
	}
	return &item.Instance{EnchantLevel: enchant}
}

// whole is v as the server holds an integer stat (accuracy, evasion, M.Atk,
// a cast's speed). A modeled stat already is one; a calibrated one is off it
// by the ratio's rounding, or is an estimate between two.
func whole(v float64) int { return int(math.Round(v)) }

// playerWorn is worn as the pipeline takes it, each at its level in enchant
// (by index, +0 past its end). An item no paperdoll position takes, or whose
// position an earlier one holds, is left out: the pipeline refuses the whole
// player for either.
func playerWorn(worn []datapack.Item, enchant []int) []creaturestat.PlayerWornItem {
	out := make([]creaturestat.PlayerWornItem, 0, len(worn))
	var taken [item.PaperdollSlots]bool
	for i, it := range worn {
		t, ok := itemTemplate(it)
		if !ok || !place(&taken, t.Slot) {
			continue
		}
		level := 0
		if i < len(enchant) {
			level = enchant[i]
		}
		out = append(out, creaturestat.PlayerWornItem{Item: modbuild.ItemOwner{Inst: instanceAt(level), Tmpl: t}})
	}
	return out
}

// place takes the paperdoll position of slot in taken, the second of a
// pair's where the first is held, and reports whether there was one.
func place(taken *[item.PaperdollSlots]bool, slot item.Slot) bool {
	sides := [2]item.Slot{slot, slot}
	switch slot {
	case item.SlotLREar:
		sides = [2]item.Slot{item.SlotLEar, item.SlotREar}
	case item.SlotLRFinger:
		sides = [2]item.Slot{item.SlotLFinger, item.SlotRFinger}
	}
	for _, s := range sides {
		if i, ok := s.PaperdollIndex(); ok && !taken[i] {
			taken[i] = true
			return true
		}
	}
	return false
}

// itemTemplate is it as the server's item template: a weapon sets its
// stats, armor and jewelry add theirs to the base, and each stat its
// <enchant> entries name takes the gain of the worn item's enchant level.
// Its crystal grade is what the player's grade penalty is judged by. ok is
// false for an item of no body part.
func itemTemplate(it datapack.Item) (*item.Template, bool) {
	slot, err := item.ParseSlot(it.BodyPart)
	if err != nil {
		return nil, false
	}
	t := &item.Template{ID: it.ID, Slot: slot, Crystal: crystal(it)}
	switch it.Type {
	case "Weapon":
		t.Kind = item.KindWeapon
		// A type the server does not know wears no kind.
		kind, _ := item.ParseWeaponType(it.Kind)
		t.Weapon = &item.WeaponDetail{Type: kind}
	case "EtcItem":
		t.Kind = item.KindEtcItem
	default:
		t.Kind = item.KindArmor
		kind, _ := item.ParseArmorType(it.Kind)
		t.Armor = item.NewArmorDetail(kind, slot)
	}
	op := item.FuncBaseAdd
	if isWeapon(it) {
		op = item.FuncSet
	}
	s := it.Stats
	for _, f := range [...]struct {
		stat string
		v    float64
	}{
		{"pAtk", s.PAtk},
		{"mAtk", s.MAtk},
		{"pDef", s.PDef},
		{"mDef", s.MDef},
		{"pAtkSpd", s.PAtkSpd},
		{"rCrit", s.RCrit},
	} {
		if f.v != 0 {
			t.Modifiers = append(t.Modifiers, item.StatModifier{Op: op, Stat: f.stat, Value: f.v})
		}
	}
	for _, name := range it.Enchants {
		// The pipeline refuses the whole player for a stat it does not know.
		if _, err := stat.ByName(name); err == nil {
			t.Modifiers = append(t.Modifiers, item.StatModifier{Op: item.FuncEnchant, Stat: name})
		}
	}
	return t, true
}

// crystal is it's crystal grade: datapack.Item.Grade counts on the server's
// scale, none then D up to S.
func crystal(it datapack.Item) item.CrystalType { return item.CrystalType(it.Grade) }

// playerSkills are the skills b hands the pipeline: its stat functions
// (passives) and, at b.Expertise, the Expertise skill whose level is the
// highest item grade worn without a penalty.
func playerSkills(b Build) []*modelskill.Definition {
	skills := passives(b.Funcs)
	if b.Expertise > 0 {
		skills = append(skills, &modelskill.Definition{
			ID: creaturestat.PlayerExpertiseSkillID, Level: b.Expertise, Activation: modelskill.ActivationPassive,
		})
	}
	return skills
}

// passives are funcs as the one passive skill that contributes them. A
// function of a condition the model cannot judge (OtherCond) is left out, as
// is one the pipeline has no skill function for: an unknown stat or
// operation, or an enchant, which only an item has.
func passives(funcs []datapack.StatFunc) []*modelskill.Definition {
	templates := make([]modelskill.FuncTemplate, 0, len(funcs))
	for _, f := range funcs {
		if f.OtherCond {
			continue
		}
		op, err := modelskill.ParseFuncOp(f.Op)
		if err != nil || op == modelskill.FuncEnchant {
			continue
		}
		if _, err := stat.ByName(f.Stat); err != nil {
			continue
		}
		templates = append(templates, modelskill.FuncTemplate{
			Op: op, Stat: f.Stat, Value: f.Value, Condition: usingCondition(f.Using, f.NotUsing),
		})
	}
	if len(templates) == 0 {
		return nil
	}
	return []*modelskill.Definition{{ID: ownID, Level: 1, Activation: modelskill.ActivationPassive, Funcs: templates}}
}

// usingKey names one <using kind> condition.
type usingKey struct {
	kinds string
	not   bool
}

// usingConditions holds one condition node per <using kind> a function has
// carried (usingKey to *modelskill.Condition), safe for concurrent use. The
// shared package compiles a node once and keeps it by the node's address, so
// a node made anew for each model call would be compiled anew each time. The
// datapack's conditions bound its size.
var usingConditions sync.Map

// usingCondition is the condition of a function that applies only while an
// item of one of kinds is worn, or with not only while none is; nil for no
// kinds.
func usingCondition(kinds []string, not bool) *modelskill.Condition {
	if len(kinds) == 0 {
		return nil
	}
	key := usingKey{strings.Join(kinds, ","), not}
	if c, ok := usingConditions.Load(key); ok {
		return c.(*modelskill.Condition)
	}
	c := &modelskill.Condition{Kind: "using", Attrs: map[string]string{"kind": key.kinds}}
	if not {
		c = &modelskill.Condition{Kind: "not", Children: []modelskill.Condition{*c}}
	}
	got, _ := usingConditions.LoadOrStore(key, c)
	return got.(*modelskill.Condition)
}
