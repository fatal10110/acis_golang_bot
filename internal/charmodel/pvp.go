package charmodel

import (
	"math"
	"strings"

	modelskill "github.com/fatal10110/acis_golang/shared/model/skill"
	"github.com/fatal10110/acis_golang/shared/skill/creaturestat"
	"github.com/fatal10110/acis_golang/shared/skill/formulas"
	"github.com/fatal10110/acis_golang/shared/skill/stat"
	"github.com/fatal10110/acis_golang/shared/skill/statbonus"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Fighter is one side of a player fight (docs/pvp/model.md): the bot, or
// the reference opponent of a row (its class template at the bot's level,
// grade-typical gear, no dyes).
type Fighter struct {
	Profile Profile
	// MaxCP is the CP bar a player loses before its HP.
	MaxCP float64
	Level int
	// CON and MEN are the final base stats landing rolls and cast breaks
	// read.
	CON, MEN int
	// Row is the behavior row the fighter plays; its archetype is what the
	// other side's Vs gates see.
	Row Row
	// Shot is what its attacks and casts are charged with.
	Shot Shot
	// Mul are the multiplier stats by the server's stat name: the landing
	// vulnerabilities (stunVuln, sleepVuln, ...) and the PvP damage bonuses
	// (pvpPhysDmg, pvpPhysSkillsDmg, pvpMagicalDmg). A stat it lacks is 1.
	Mul map[string]float64
}

// mulStats are the stats a Fighter's Mul holds (skill/stat/stat.go names).
var mulStats = []string{
	"stunVuln", "sleepVuln", "rootVuln", "paralyzeVuln", "poisonVuln", "bleedVuln",
	"debuffVuln", "derangementVuln", "cancelVuln",
	"pvpPhysDmg", "pvpPhysSkillsDmg", "pvpMagicalDmg",
}

// mul is the fighter's multiplier stat name, 1 when it has none.
func (f Fighter) mul(name string) float64 {
	if v, ok := f.Mul[name]; ok {
		return v
	}
	return 1
}

// ModelFighter derives a fighter from b through the stat pipeline Model
// runs: the profile, max CP (the class's CP at its level times the CON
// bonus, skill/funcs/vitals.go MaxCpMul), the final CON and MEN and the
// multiplier stats of its gear, sets and buffs in b.Funcs (a jewel's
// addMul v leaves 1 - v/100). The caller sets Row and Shot.
func ModelFighter(b Build) Fighter {
	p, pl := derive(b)
	c, facts := pl.Chain, pl.Facts
	level := max(b.Level, 1)
	f := Fighter{
		Profile: p,
		Level:   level,
		CON:     creaturestat.PlayerAttribute(c, facts, stat.StatCON),
		MEN:     creaturestat.PlayerAttribute(c, facts, stat.StatMEN),
	}
	if base := tableAt(b.Class.CPTable, level); base > 0 {
		f.MaxCP = creaturestat.PlayerMaxCP(c, facts, base)
	}
	for _, name := range mulStats {
		s, err := stat.ByName(name)
		if err != nil {
			continue
		}
		// The vulnerabilities start from the elemental term, 1 for the
		// element-less skills the rows cast (formula.go
		// ElementalSkillModifier).
		if v := creaturestat.PlayerStat(c, facts, s, 1, nil, nil); v != 1 {
			if f.Mul == nil {
				f.Mul = make(map[string]float64)
			}
			f.Mul[name] = v
		}
	}
	return f
}

// LandRate is the percent chance skill s cast by caster lands on target
// (skill/formulas/skillsuccess.go SkillSuccessRate, model/actor/creature/
// formula.go resolveLandingInput): base x stat x vuln x matk x level, held
// to 1..99; the server lands it when an integer roll in [0, 100) is under
// it. A perfect shield block and the skills that ignore resists are out of
// the model.
func LandRate(s datapack.Skill, caster, target Fighter) float64 {
	d := definition(s)
	return landRate(s, d.LandingPower(), d.LandingEffectType(), caster, target)
}

// landRate is LandRate from base resisted as typ.
func landRate(s datapack.Skill, base float64, typ string, caster, target Fighter) float64 {
	return formulas.SkillSuccessRate(formulas.SkillSuccessInput{
		BaseChance:    base,
		StatModifier:  statModifier(target, typ, s.Magic),
		VulnModifier:  vulnerability(target, typ),
		MAtkModifier:  matkModifier(s, caster, target),
		LevelModifier: levelModifier(s, caster.Level, target.Level),
	})
}

// definition is what the server's landing rules read of s (model/skill
// landing.go).
func definition(s datapack.Skill) modelskill.Definition {
	d := modelskill.NewDefinition(passiveID, 1, "", modelskill.DefinitionAttrs{
		SkillType: modelskill.SkillType(s.Type),
		Power:     float32(s.Power),
		Extra:     modelskill.Extra{EffectType: s.EffectType, EffectPower: s.EffectPower},
	})
	for _, e := range s.Effects {
		d.Effects = append(d.Effects, modelskill.EffectTemplate{EffectType: e.EffectType, EffectPower: e.EffectPower})
	}
	return d
}

// effectLand is the percent chance effect e of skill s lands. The skill's
// own roll comes first (handler/skill damage.go, continuous.go,
// disablers.go: checkSkillSuccessBSSWithShield), and only a landed skill
// rolls each effect with its own effect power (apply.go
// applyEffectsWithLanding, ResolveEffectSuccessInput): an effect without
// one lands with the skill, one without a type rolls its bare power, a
// CANCEL always lands, any other resists as its type.
func effectLand(s datapack.Skill, e datapack.Effect, caster, target Fighter) float64 {
	skill := LandRate(s, caster, target)
	switch {
	case e.EffectPower < 0:
		return skill
	case e.EffectType == "":
		return skill * e.EffectPower / 100
	case typeKey(e.EffectType) == "CANCEL":
		return skill
	}
	return skill * landRate(s, e.EffectPower, e.EffectType, caster, target) / 100
}

// typeKey is a skill or effect type as the server compares it
// (formula.go SkillTypeKey).
func typeKey(s string) string {
	return strings.ToUpper(strings.TrimSpace(s))
}

// statModifier is the target's base stat term (formula.go
// SkillStatModifier): 2 - sqrt(CON bonus) for a stun, bleed or poison,
// 2 - sqrt(MEN bonus) for a magic sleep, debuff and the like, at least 0;
// else 1.
func statModifier(target Fighter, typ string, magic bool) float64 {
	switch typeKey(typ) {
	case "STUN", "BLEED", "POISON":
		return max(0, 2-math.Sqrt(statbonus.CONBonus[statbonus.ClampIndex(target.CON)]))
	case "SLEEP", "DEBUFF", "WEAKNESS", "ERASE", "ROOT", "MUTE", "FEAR", "BETRAY", "CONFUSION", "AGGREDUCE_CHAR", "PARALYZE":
		if magic {
			return max(0, 2-math.Sqrt(statbonus.MENBonus[statbonus.ClampIndex(target.MEN)]))
		}
	}
	return 1
}

// vulnStats are the vulnerability stat each landing type resists through
// (formula.go SkillVulnerability).
var vulnStats = map[string]string{
	"BLEED": "bleedVuln", "POISON": "poisonVuln", "STUN": "stunVuln",
	"PARALYZE": "paralyzeVuln", "ROOT": "rootVuln", "SLEEP": "sleepVuln",
	"MUTE": "derangementVuln", "FEAR": "derangementVuln", "BETRAY": "derangementVuln",
	"AGGDEBUFF": "derangementVuln", "AGGREDUCE_CHAR": "derangementVuln",
	"ERASE": "derangementVuln", "CONFUSION": "derangementVuln",
	"DEBUFF": "debuffVuln", "WEAKNESS": "debuffVuln", "CANCEL": "cancelVuln",
}

// vulnerability is the target's vulnerability to typ: its matching stat
// over the elemental term (1 here), 1 for a type none matches.
func vulnerability(target Fighter, typ string) float64 {
	if name, ok := vulnStats[typeKey(typ)]; ok {
		return target.mul(name)
	}
	return 1
}

// matkModifier is the caster's M.Atk against the target's M.Def for a magic
// skill (formula.go SkillMAtkModifier): 11 x sqrt(M.Atk) / M.Def, M.Atk
// x4 with a blessed spiritshot; 1 for any other skill.
func matkModifier(s datapack.Skill, caster, target Fighter) float64 {
	if !s.Magic {
		return 1
	}
	mAtk := caster.Profile.MAtk
	if caster.Shot == BlessedSpiritshot {
		mAtk *= 4
	}
	return math.Sqrt(mAtk) / max(target.Profile.MDef, 1) * 11
}

// levelModifier is the level term (formula.go SkillLevelModifier): with a
// lvlDepend, 1 + 0.005 x delta (0.01 below 0), delta the skill's magicLvl
// (or the caster's level) plus lvlDepend minus the target's level; 1
// without.
func levelModifier(s datapack.Skill, casterLevel, targetLevel int) float64 {
	if s.LevelDepend == 0 {
		return 1
	}
	level := casterLevel
	if s.MagicLevel > 0 {
		level = s.MagicLevel
	}
	delta := level + s.LevelDepend - targetLevel
	scale := 0.005
	if delta < 0 {
		scale = 0.01
	}
	return 1 + scale*float64(delta)
}

// CastBreakChance is the percent chance a hit of damage breaks the magic
// cast of a caster of MEN men inside its interrupt window
// (skill/formulas/cast.go CastBreakRate, CastBreaks): 15 + sqrt(13 x
// damage) - (MEN bonus x 100 - 100), held to 1..99.
func CastBreakChance(damage float64, men int) float64 {
	rate := formulas.CastBreakRate(max(damage, 0), statbonus.ClampIndex(men), nil)
	return min(max(rate, 1), 99)
}
