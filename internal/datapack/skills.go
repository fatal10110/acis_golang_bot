package datapack

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/skill"
	"github.com/fatal10110/acis_golang/shared/skill/conditions"
)

// Skill is what bots derive from one level of a shared skill definition
// (skill.Definition) to weigh potions, buffs and builds with, and to cast it
// from: whether it is a potion's, how and on what it is cast, what it costs,
// the charges it needs, how it lands on a resisting target, what it cures,
// the effects it lands, with their stack types, and the stat functions it
// applies.
type Skill struct {
	// ID is the skill's id (its key's): what the server tells Backstab by.
	ID   int32
	Name string
	// Type is skillType (BUFF, CHARGEDAM, CONT, ...), OperateType is
	// operateType (ACTIVE, PASSIVE, TOGGLE, ...) and Target is target (ONE,
	// SELF, UNDEAD, ...), each in the server's spelling.
	Type, OperateType, Target string
	// WeaponsAllowed are the weapon kinds of weaponsAllowed (DUALFIST,
	// SWORD, ...), split on "," and trimmed as the server's mask reads them;
	// nil when the skill casts with any weapon.
	WeaponsAllowed []string
	// HitTime and ReuseDelay are hitTime and reuseDelay (default 0): how
	// long the cast takes and how long until the skill may be cast again.
	HitTime, ReuseDelay time.Duration
	// CoolTime is coolTime (default 0): how long the caster stays in the
	// cast after its hit, scaled by the speed as HitTime is.
	CoolTime time.Duration
	// StaticHitTime is staticHitTime, a cast whose hit and cool time no
	// speed or spiritshot scales, and StaticReuse staticReuse, a reuse no
	// speed or reuse rate scales (cast/controller.go buildPlan).
	StaticHitTime, StaticReuse bool
	// MPConsume is mpConsume (default 0), the MP a cast costs when it
	// lands, and MPInitialConsume mpInitialConsume (default 0), the MP it
	// costs up front: the server charges a cast both (cast/controller.go
	// CanCast).
	MPConsume, MPInitialConsume int
	// Dance is isDance (default false), a dance or song, and NextDanceCost
	// nextDanceCost (default 0): a dance's cast costs that much more MP
	// for each dance or song already on the caster (cast/player_actor.go
	// MPCost).
	Dance         bool
	NextDanceCost int
	// ItemConsumeID is itemConsumeId and ItemConsumeCount itemConsumeCount
	// (both default 0): the item a cast consumes and how many of it (Spirit
	// Ore, Energy Stones). The server refuses the cast of a caster carrying
	// fewer (cast/controller.go CanCast, ErrNotEnoughItems) and charges
	// nothing unless both are above 0.
	ItemConsumeID    int32
	ItemConsumeCount int32
	// NPCID is npcId (default 0): the NPC template a SUMMON skill's level
	// summons, read per level from its #npcIds table (skill 1276 level 1
	// summons 14207, level 14 summons 14220; docs/servitors.md section 3).
	NPCID int32
	// The summon's lifetime and upkeep (a SUMMON skill's;
	// network/summon_spawn.go): ItemConsumeIDOT is
	// itemConsumeIdOT and ItemConsumeCountOT itemConsumeCountOT (both
	// default 0), the item and count the owner pays at each upkeep
	// checkpoint; ItemConsumeSteps is itemConsumeSteps (default 0), the
	// lifetime cut into ItemConsumeSteps+1 checkpoints, none with steps 0
	// or no item (summon/lifetime.go InitialNextConsumeTime);
	// SummonLifetime is summonTotalLifeTime (default 1200000 ms; read for a
	// SUMMON skill only, 0 for any other), and
	// SummonLostIdle and SummonLostActive summonTimeLostIdle and
	// summonTimeLostActive (default 0): the lifetime a second costs it
	// with its owner out of and in combat (summon/live_lifecycle.go
	// TickServitor).
	ItemConsumeIDOT, ItemConsumeCountOT int32
	ItemConsumeSteps                    int32
	SummonLifetime                      time.Duration
	SummonLostIdle, SummonLostActive    time.Duration
	// ExpPenalty is expPenalty (default 0): the share of the experience
	// its owner loses while the summon is out (data/manager/npcs_rewards.go).
	ExpPenalty float64
	// Power is power (default 0), the skill's base damage or heal.
	Power float64
	// BaseLandRate is baseLandRate (default 0): a blow's base landing
	// chance (creature/formula.go ResolveBlowInput), a blow of 0 never
	// lands. BaseCritRate is baseCritRate (default 0 for a PDAM or BLOW
	// skill, -1 for any other): a physical skill's base critical chance,
	// which STR scales (PhysicalSkillCrit); 0 or less never crits.
	BaseLandRate, BaseCritRate int
	// NumCharges is numCharges, the charges a cast spends (or a charging
	// skill adds), and MaxCharges maxCharges, the most a charging skill
	// holds; both default to 0.
	NumCharges, MaxCharges int
	// Charges is the skill's <cond><player Charges/></cond>, the zero value
	// for none.
	Charges ChargeCond
	// Potion is isPotion: the skill of a potion etc item.
	Potion bool
	// Radius is skillRadius (default 80): how far around its center an
	// area skill reaches.
	Radius int32
	// Magic is isMagic: a magic skill, whose landing and damage the
	// server rolls on M. Atk and M. Def.
	Magic bool
	// Debuff is isDebuff, Offensive is offensive, which defaults by the
	// skill's type, debuff and target (skill.NewDefinition).
	// NextActionAttack is nextActionAttack: the caster attacks its target
	// once the cast ends.
	Debuff, Offensive, NextActionAttack bool
	// MagicLevel is magicLvl and LevelDepend lvlDepend (both default 0):
	// the level the server weighs a landing roll at and how strongly the
	// caster's level counts in it.
	MagicLevel, LevelDepend int
	// AbnormalLevel is abnormalLvl and EffectAbnormalLevel
	// effectAbnormalLvl (both default -1): the level of the abnormal the
	// skill, or the effect it lands (a bleed, a poison), is.
	AbnormalLevel, EffectAbnormalLevel int
	// EffectType is effectType (default ""), the skill type the landing
	// roll of the skill's effect is resisted as (BLEED, STUN, ...), and
	// EffectPower effectPower (default 0) that roll's base chance.
	EffectType  string
	EffectPower int
	// NegateStats are negateStats, split on white space: the skill and
	// effect types a cure removes (POISON, BLEED, ...), nil for none; it
	// removes them up to NegateLevel, negateLvl (default -1, any level).
	NegateStats []string
	NegateLevel int
	// CastRange is castRange (default 0): how far from its target the
	// server casts the skill without walking the caster first, before
	// both collision radii are added (network/magic_skill.go
	// walkToCastTarget). A negative one takes no approach at all.
	CastRange int32
	// Effects are the effects of the skill's <for> blocks at this level: the
	// ones it lands on its target, then the ones it lands on its caster
	// (self="1"), each in file order; nil for none.
	Effects []Effect
	// Funcs are the stat functions directly in the skill's <for> blocks at
	// this level (a passive's, a set skill's, an item skill's), in file
	// order; nil for none. The functions an effect applies are the
	// effect's Funcs.
	Funcs []StatFunc
}

// ChargeCond is a skill's Charges condition: <player Charges="Min"/> lets
// the cast through with at least Min charges (skill/conditions Charges);
// under <not> (Not) it refuses the cast from Min charges up, as a charging
// skill at its maximum. Min 0 means the skill has no such condition.
type ChargeCond struct {
	Min int
	Not bool
}

// StatFunc is one stat function (<add>, <mul>, ...) of a skill level: Op
// applies Value to Stat.
type StatFunc struct {
	// Op is the element name, spelled as the server's funcOpTags (add,
	// addMul, sub, subDiv, mul, basemul, div, set, enchant, baseadd).
	Op    string
	Stat  string
	Value float64
	// Using are the item kinds (SWORD, LIGHT, MAGIC, ...) of the function's
	// <using kind> condition: it applies only while an equipped item is of
	// one of them, or with NotUsing (<not><using/></not>) only while none
	// is. nil for no such condition.
	Using    []string
	NotUsing bool
	// OtherCond is set when the function's condition is anything but a
	// plain or negated <using kind> (a <player hp>, a <game night>, an
	// <and>): the reader keeps no detail of it, so the function applies
	// only some of the time.
	OtherCond bool
}

// Effect is one <effect> of a skill level.
type Effect struct {
	// Name is the effect implementation: Buff, HealOverTime, ...
	Name string
	// StackType and StackOrder decide what lands over what: of two
	// effects of one stack type the server keeps the one of the higher
	// order. StackType is "none" for an effect that stacks with any.
	StackType  string
	StackOrder float64
	// Time is the effect's time attribute and Count its count: a buff
	// lasts Time seconds; an over-time effect ticks Count times, Time
	// seconds apart.
	Time, Count int
	// Value is the effect's val: what an over-time heal restores a tick.
	Value float64
	// EffectType is the effect's effectType (default ""), the skill type
	// its own landing roll is resisted as, and EffectPower its effectPower,
	// that roll's base chance; -1 when the effect sets none, which lands
	// with the skill (data/xml/effectgrammar.go readEffectTemplate).
	EffectType  string
	EffectPower float64
	// Funcs are the stat functions the effect applies while it lasts (a
	// Buff's vulnerabilities), in file order; nil for none.
	Funcs []StatFunc
}

// firstEnchantLevel is the lowest level of an enchant route (101 and up,
// 141 and up): the regular levels are under it, and bots learn no other.
// The server's loader reads a skill's levels as 1 to its levels attribute
// and keeps the enchanted ones apart from them by number.
const firstEnchantLevel = 101

// LoadSkills reads the skill definitions under dir with the server's loader
// (sharedxml.LoadSkillDefinitions) and derives a Skill from every regular
// level of it. As on the server, a level that does not build is left out
// with every later skill of its file or, for a level's own values, with the
// later levels of its route, and reported to opts (sharedxml.OnProblem). A
// level with a condition that does not compile, or whose clause holds no
// condition, is still returned; Load reports it and leaves it out
// (leaveOutUncompiled).
func LoadSkills(dir string, opts ...sharedxml.Option) (map[SkillRef]Skill, error) {
	skills, _, err := loadSkills(dir, opts...)
	return skills, err
}

// loadSkills is LoadSkills that also returns the server's table, which the
// NPC templates' loader checks their skills against.
func loadSkills(dir string, opts ...sharedxml.Option) (map[SkillRef]Skill, *skill.Table, error) {
	table, err := sharedxml.LoadSkillDefinitions(dir, opts...)
	if err != nil {
		return nil, nil, fmt.Errorf("datapack: %w", err)
	}
	defs := table.All()
	skills := make(map[SkillRef]Skill, len(defs))
	for i := range defs {
		d := &defs[i]
		if d.Level >= firstEnchantLevel {
			continue
		}
		skills[SkillRef{ID: int32(d.ID), Level: int32(d.Level)}] = newSkill(d)
	}
	return skills, table, nil
}

// leaveOutUncompiled reports each level of skills one of whose conditions
// does not compile, or compiles to none (conditions.Compile returns nil: an
// unknown element, a leaf with no attribute it recognizes, a <not> with no
// child, the zero clause), and removes it: the server keeps such a level and
// refuses every cast of it (EvaluateSkill aborts on a clause whose root
// holds nothing, whatever the other clauses say), so a bot has no use for
// it. A passive level stays, as nothing casts it and its stat functions
// apply all the same, a nil gate being no gate. A root that is a <not> (or a
// chain of them) around a node that holds nothing is caught as well: the
// server evaluates the root of every clause, and the nil child aborts the
// evaluation as a nil root does. A <not> or <and> deeper in the tree is
// not looked into: whether its evaluation is reached depends on the other
// clauses. dir is the skills directory: a definition does not say which
// file it is from.
func leaveOutUncompiled(skills map[SkillRef]Skill, table *skill.Table, dir string, report func(sharedxml.Problem)) {
	for _, d := range table.All() {
		ref := SkillRef{ID: int32(d.ID), Level: int32(d.Level)}
		if _, ok := skills[ref]; !ok {
			continue
		}
		for _, c := range d.Conditions {
			cond, err := conditions.Compile(c.Root)
			if err == nil && holdsNothing(cond) {
				err = noConditionError(c.Root.Kind)
			}
			if err != nil {
				report(sharedxml.Problem{
					Kind: sharedxml.RejectedRow, File: dir, Element: "list/skill/cond",
					Err: fmt.Errorf("skill %d level %d: %w", d.ID, d.Level, err),
				})
				if d.Activation != skill.ActivationPassive {
					delete(skills, ref)
				}
				break
			}
		}
	}
}

// holdsNothing reports a compiled root that is nil, or a <not> chain ending
// in nil.
func holdsNothing(cond conditions.Condition) bool {
	for {
		not, ok := cond.(conditions.Not)
		if !ok {
			return cond == nil
		}
		cond = not.Condition
	}
}

// noConditionError names a clause whose root holds no condition; kind is the
// root's element name, empty for the zero clause.
func noConditionError(kind string) error {
	if kind == "" {
		return errors.New("condition: empty clause holds no condition")
	}
	return fmt.Errorf("condition: <%s> holds no condition", kind)
}

// newSkill derives the Skill of one definition.
func newSkill(d *skill.Definition) Skill {
	x := d.Extra()
	sk := Skill{
		ID: int32(d.ID), Name: d.Name, Potion: d.Potion, CastRange: int32(d.CastRange),
		Type: string(d.SkillType), OperateType: d.Activation.String(), Target: d.Target.String(),
		WeaponsAllowed: splitKinds(x.WeaponsAllowed),
		HitTime:        milliseconds(d.HitTime), ReuseDelay: milliseconds(d.ReuseDelay),
		CoolTime:      milliseconds(d.CoolTime),
		StaticHitTime: d.StaticHitTime, StaticReuse: d.StaticReuse,
		MPConsume: d.MPConsume, MPInitialConsume: d.MPInitialConsume,
		Dance: d.Dance, NextDanceCost: x.NextDanceCost,
		ItemConsumeID: int32(d.ItemConsumeID), ItemConsumeCount: int32(d.ItemConsumeCount),
		NPCID:           int32(x.NpcID),
		ItemConsumeIDOT: int32(x.ItemConsumeIDOT), ItemConsumeCountOT: int32(x.ItemConsumeCountOT),
		ItemConsumeSteps: int32(x.ItemConsumeSteps),
		SummonLostIdle:   milliseconds(x.SummonTimeLostIdle), SummonLostActive: milliseconds(x.SummonTimeLostActive),
		ExpPenalty:   float64(x.ExpPenalty),
		Power:        float64(d.Power),
		BaseLandRate: x.BaseLandRate, BaseCritRate: d.BaseCritRate,
		NumCharges: x.NumCharges, MaxCharges: x.MaxCharges,
		Charges: chargeCond(d.Conditions),
		Radius:  int32(d.Radius), Magic: d.Magic,
		Debuff: d.Debuff, Offensive: d.Offensive, NextActionAttack: d.NextActionIsAttack,
		MagicLevel: d.MagicLevel, LevelDepend: d.LevelDepend,
		AbnormalLevel: d.AbnormalLevel, EffectAbnormalLevel: x.EffectAbnormalLevel,
		EffectType: x.EffectType, EffectPower: x.EffectPower,
		NegateLevel: x.NegateLevel,
		Funcs:       statFuncs(d.Funcs),
	}
	if len(x.NegateTypes) > 0 {
		sk.NegateStats = slices.Clone(x.NegateTypes)
	}
	// The loader defaults summonTotalLifeTime for every skill; only a
	// SUMMON skill has a summon to time.
	if d.SkillType == skill.SkillTypeSummon {
		sk.SummonLifetime = milliseconds(x.SummonTotalLifeTime)
	}
	for _, effects := range [...][]skill.EffectTemplate{d.Effects, x.SelfEffects} {
		for _, e := range effects {
			sk.Effects = append(sk.Effects, Effect{
				Name: e.Name, StackType: e.StackType, StackOrder: e.StackOrder,
				Time: e.Time, Count: e.Count, Value: e.Value,
				EffectType: e.EffectType, EffectPower: e.EffectPower,
				Funcs: statFuncs(e.Funcs),
			})
		}
	}
	return sk
}

// milliseconds is a definition's time, ms milliseconds, as a Duration.
func milliseconds(ms int) time.Duration { return time.Duration(ms) * time.Millisecond }

// chargeCond is the Charges condition among a definition's conditions (its
// <cond> elements): the first whose predicate is <player Charges>, or <not>
// of one; the zero value for none. The attribute's name is matched and its
// value read as the server does (conditions.DecodeInt).
func chargeCond(conds []skill.ConditionClause) ChargeCond {
	for _, c := range conds {
		pred, not := c.Root, false
		if pred.Kind == "not" && len(pred.Children) > 0 {
			pred, not = pred.Children[0], true
		}
		if pred.Kind != "player" {
			continue
		}
		for _, name := range slices.Sorted(maps.Keys(pred.Attrs)) {
			if !strings.EqualFold(name, "charges") {
				continue
			}
			if n, err := conditions.DecodeInt(pred.Attrs[name]); err == nil {
				return ChargeCond{Min: n, Not: not}
			}
		}
	}
	return ChargeCond{}
}

// statFuncs derives the StatFunc of every function template; nil for none.
func statFuncs(templates []skill.FuncTemplate) []StatFunc {
	var funcs []StatFunc
	for _, t := range templates {
		funcs = append(funcs, statFunc(t))
	}
	return funcs
}

// statFunc derives one StatFunc: of its condition, only a plain or negated
// <using kind> is kept.
func statFunc(t skill.FuncTemplate) StatFunc {
	fn := StatFunc{Op: t.Op.String(), Stat: t.Stat, Value: t.Value}
	if t.AttachCondition != nil {
		fn.OtherCond = true
		return fn
	}
	cond := t.Condition
	if cond == nil {
		return fn
	}
	not := false
	if cond.Kind == "not" && len(cond.Children) == 1 {
		cond, not = &cond.Children[0], true
	}
	kind, ok := cond.Attrs["kind"]
	if cond.Kind != "using" || !ok || len(cond.Attrs) != 1 || len(cond.Children) != 0 {
		fn.OtherCond = true
		return fn
	}
	fn.Using, fn.NotUsing = splitKinds(kind), not
	return fn
}

// splitKinds splits a "," separated item kind list, trimming each kind
// as the server's ParseWornKindMask does; nil for "".
func splitKinds(s string) []string {
	if s == "" {
		return nil
	}
	kinds := strings.Split(s, ",")
	for i, k := range kinds {
		kinds[i] = strings.TrimSpace(k)
	}
	return kinds
}
