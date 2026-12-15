package charmodel

import (
	"math"
	"time"

	modelskill "github.com/fatal10110/acis_golang/shared/model/skill"
	"github.com/fatal10110/acis_golang/shared/skill/formulas"
	"github.com/fatal10110/acis_golang/shared/skill/statbonus"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Shot is the shot an attack is charged with.
type Shot int

const (
	NoShot Shot = iota
	// Soulshot is a soulshot on a physical attack, a spiritshot on a magic
	// one.
	Soulshot
	// BlessedSpiritshot is a blessed spiritshot on a magic attack; on a
	// physical one it counts as a soulshot.
	BlessedSpiritshot
)

// Attack is what a fight is fought with: a plain melee hit when Power is 0
// and Magic is false, else one skill cast over and over (a physical one
// with melee hits in its reuse gap, periodDamage).
type Attack struct {
	// Magic marks a magic skill: M.Atk against M.Def, timed by cast speed.
	Magic bool
	// Power is the skill's power.
	Power float64
	// HitTime, CoolTime and Reuse are the skill's base hit time, cool time
	// and reuse delay, before the attack or cast speed scales them.
	HitTime, CoolTime, Reuse time.Duration
	// StaticHitTime keeps the hit and cool time as they are, StaticReuse
	// the reuse: no speed, spiritshot or reuse rate scales them.
	StaticHitTime, StaticReuse bool
	// MPCost is the MP one cast takes.
	MPCost float64
	Shot   Shot
	// Blow marks a physical skill of type BLOW (Deadly Blow, Backstab): it
	// lands on a roll of LandRate and the caster's DEX (BlowLandRate) and
	// deals BlowDamage when it does.
	Blow bool
	// LandRate is a blow's baseLandRate; CritRate is a physical skill's
	// (PDAM or BLOW) baseCritRate, the base of the critical STR scales
	// (SkillCritRate). Both are 0 or less for none.
	LandRate, CritRate float64
	// Backstab marks the blow of skill id 30, the one skill the server
	// lands by its own rule: 30 per mille from the target's front
	// (formulas.BlowRateInput.Backstab).
	Backstab bool
}

// backstabID is Backstab's skill id (model/actor/creature/formula.go
// ResolveBlowInput).
const backstabID = 30

// Timed is a with s's base cast timing, its static flags and whether it is
// Backstab. A fusion
// channel or a timed signet keeps all of it unscaled whatever the flags
// (cast/controller.go FusionTimeline).
func (a Attack) Timed(s datapack.Skill) Attack {
	typ := modelskill.SkillType(typeKey(s.Type))
	fusion := typ == modelskill.SkillTypeFusion || typ == modelskill.SkillTypeSignetCastTime
	a.HitTime, a.CoolTime, a.Reuse = s.HitTime, s.CoolTime, s.ReuseDelay
	a.StaticHitTime, a.StaticReuse = s.StaticHitTime || fusion, s.StaticReuse || fusion
	a.Backstab = s.ID == backstabID
	return a
}

// never is the time a fight that deals no damage takes.
const never = time.Duration(math.MaxInt64)

// PhysicalDamage is a melee hit's damage (formulas.PhysicalAttackDamage)
// without the random, position, race and elemental factors: pAtk*77/pDef,
// doubled by a soulshot, at least 1; 0 for a profile of no P.Atk, which the
// fight model reads as an attacker that does not attack.
func PhysicalDamage(pAtk, pDef float64, soulshot bool) float64 {
	return physicalDamage(pAtk, pDef, soulshot, 1)
}

// physicalDamage is PhysicalDamage on a target of weapon vulnerability
// vuln.
func physicalDamage(pAtk, pDef float64, soulshot bool, vuln float64) float64 {
	return formulas.PhysicalAttackDamage(formulas.PhysicalAttackInput{
		AttackPower: pAtk, Defence: max(pDef, 1), SoulShot: soulshot, NoDamage: pAtk <= 0,
		PosMul: 1, ElementalMul: 1, RandomMul: 1, RaceMul: 1, WeaponVulnMul: vuln, PvPMul: 1,
	})
}

// PhysicalSkillDamage is a physical skill's damage
// (formulas.PhysicalSkillDamage), without the same factors.
func PhysicalSkillDamage(pAtk, power, pDef float64, soulshot bool) float64 {
	return physicalSkillDamage(pAtk, power, pDef, soulshot, 1)
}

// physicalSkillDamage is PhysicalSkillDamage on a target of weapon
// vulnerability vuln.
func physicalSkillDamage(pAtk, power, pDef float64, soulshot bool, vuln float64) float64 {
	return formulas.PhysicalSkillDamage(formulas.PhysicalSkillInput{
		AttackPower: pAtk, SkillPower: power, Defence: max(pDef, 1), SoulShot: soulshot,
		ElementalMul: 1, RandomMul: 1, RaceMul: 1, WeaponVulnMul: vuln, PvPMul: 1,
	})
}

// BlowDamage is a landed blow's damage (formulas.BlowDamage) on a monster,
// before its own critical. The random factor averages 1, and the critical
// damage and position factors are 1 from the front with no buff or toggle
// the model leaves out.
func BlowDamage(pAtk, power, pDef float64, soulshot bool) float64 {
	return blowDamage(pAtk, power, pDef, soulshot, false, 1, 1)
}

// blowDamage is BlowDamage, on a player when pvp with the PvP bonus mul,
// the target's dagger vulnerability daggerVuln: the server takes it for
// every blow, whatever the weapon (formula.go ResolveBlowInput).
func blowDamage(pAtk, power, pDef float64, soulshot, pvp bool, mul, daggerVuln float64) float64 {
	return formulas.BlowDamage(formulas.BlowInput{
		AttackPower: pAtk, SkillPower: power, Defence: max(pDef, 1), SoulShot: soulshot, IsPvP: pvp, PvPMul: mul,
		RandomMul: 1, PosMul: 1, CritDamageMul: 1, CritDamagePosMul: 1, CritVulnMul: 1, DaggerVulnMul: daggerVuln,
	})
}

// BlowLandRate is the per mille chance blow a by p lands
// (formulas.BlowLandRate) from the target's front, where a monster fighting
// the caster faces it: a's base rate by p's DEX and blow rate, Backstab's
// own rate for it.
func BlowLandRate(p Profile, a Attack) float64 {
	return formulas.BlowLandRate(formulas.BlowRateInput{
		BaseRate: a.LandRate, DexMul: statbonus.DEXBonus[statbonus.ClampIndex(p.DEX)], BlowMul: rate(p.BlowRate),
		Front: true, Backstab: a.Backstab,
	})
}

// SkillCritRate is the per mille chance a physical skill of base critical
// rate base (a whole number, as the datapack holds it) crits for a caster of
// STR str (formulas.SkillCritRate), doubling its damage, held to 1000: the
// server's roll in [0, 1000) crits every time from there, and the model
// averages over it.
func SkillCritRate(base float64, str int) float64 {
	return min(formulas.SkillCritRate(int(base), statbonus.ClampIndex(str)), 1000)
}

// MagicDamage is a magic skill's damage (formulas.MagicDamage) when it
// neither fails nor crits: 91*sqrt(mAtk*shot)/mDef*power, shot 2 for a
// spiritshot and 4 for a blessed one.
func MagicDamage(mAtk, mDef, power float64, shot Shot) float64 {
	return formulas.MagicDamage(formulas.MagicDamageInput{
		MAtk: mAtk, MDef: max(mDef, 1), SkillPower: power,
		SoulShot: shot == Soulshot, BlessedSoulShot: shot == BlessedSpiritshot,
		PvPMul: 1, ElementalMul: 1,
	})
}

// HitRate is the per mille chance a melee hit lands (formulas.HitRate) on
// even ground, by day, from the front.
func HitRate(accuracy, evasion float64) float64 {
	return float64(formulas.HitRate(whole(accuracy), whole(evasion), 0, false, false, true))
}

// AttackInterval is the time between two melee swings at attack speed
// pAtkSpd (formulas.TimeBetweenAttacks).
func AttackInterval(pAtkSpd float64) time.Duration {
	return time.Duration(formulas.TimeBetweenAttacks(max(int(pAtkSpd), 1))) * time.Millisecond
}

// swingInterval is the time between two plain attacks of p
// (attack/controller.go DoAttack): the next attack starts when the swing
// finishes (ai/player.go PlayerAttack.FinishedAttack), in the whole
// milliseconds of formulas.SwingTiming over the attack time. A bow is not a
// swing: it lands at the attack time and waits its reuse after it
// (formulas.BowReuse, the speed in whole points).
func swingInterval(p Profile) time.Duration {
	attack := int(AttackInterval(p.PAtkSpd) / time.Millisecond)
	_, finish := formulas.SwingTiming(attack, p.Dual)
	if p.BowReuse > 0 {
		finish = attack + formulas.BowReuse(int(p.BowReuse.Milliseconds()), max(int(p.PAtkSpd), 1))
	}
	return time.Duration(finish) * time.Millisecond
}

// castPeriod is the time between two casts of a: its cast time (castTime)
// and its reuse, scaled by p's reuse rate and the speed that times it
// unless it is static (formulas.SkillReuse), whichever is longer.
func castPeriod(p Profile, a Attack) time.Duration {
	reuse := int(a.Reuse.Milliseconds())
	if !a.StaticReuse {
		rated := p.ReuseRate
		if a.Magic {
			rated = p.MagicReuseRate
		}
		reuse = formulas.SkillReuse(reuse, rate(rated), whole(castSpeed(p, a)))
	}
	return max(castTime(p, a), time.Duration(reuse)*time.Millisecond)
}

// launchSplitMin is the scaled hit time, in milliseconds, a cast must
// exceed for the server to hold a player caster for the cool time after it
// (cast/controller.go buildPlan).
const launchSplitMin = 410

// castTime is how long one cast of a keeps p in it (formulas.CastTime; a
// spiritshot is what charges a magic cast; a static hit and cool time stay
// as they are): the hit time, and after a hit time over launchSplitMin the
// cool time.
func castTime(p Profile, a Attack) time.Duration {
	hit, cool := int(a.HitTime.Milliseconds()), int(a.CoolTime.Milliseconds())
	if !a.StaticHitTime {
		speed := whole(castSpeed(p, a))
		hit, cool = formulas.CastTime(a.Magic, a.Shot != NoShot, speed, speed, hit, cool)
	}
	if hit > launchSplitMin {
		hit += cool
	}
	return time.Duration(hit) * time.Millisecond
}

// castSpeed is the speed that times a: cast speed for magic, attack speed
// else, at least 1.
func castSpeed(p Profile, a Attack) float64 {
	if a.Magic {
		return max(p.MAtkSpd, 1)
	}
	return max(p.PAtkSpd, 1)
}

// hitDamage is the expected damage of one action of a by p on target: a
// melee hit weighed by its hit rate and critical rate (a critical doubles
// it), a magic skill's plain damage, a physical skill's weighed by its
// critical rate (SkillCritRate, a critical doubles it), a blow's also by
// its landing rate (BlowLandRate: a blow that does not land deals
// nothing). A physical hit is weighed by target's vulnerability to p's
// weapon, a blow by its dagger one; magic by neither.
func hitDamage(p Profile, a Attack, target Profile) float64 {
	vuln := target.WeaponVuln.Of(p.Weapon)
	switch {
	case a.Magic:
		return MagicDamage(p.MAtk, target.MDef, a.Power, a.Shot)
	case a.Blow:
		d := blowDamage(p.PAtk, a.Power, target.PDef, a.Shot != NoShot, false, 1, target.WeaponVuln.Of("DAGGER"))
		return d * BlowLandRate(p, a) / 1000 * (1 + SkillCritRate(a.CritRate, p.STR)/1000)
	case a.Power > 0:
		return physicalSkillDamage(p.PAtk, a.Power, target.PDef, a.Shot != NoShot, vuln) * (1 + SkillCritRate(a.CritRate, p.STR)/1000)
	}
	d := physicalDamage(p.PAtk, target.PDef, a.Shot != NoShot, vuln)
	return d * HitRate(p.Accuracy, target.Evasion) / 1000 * (1 + p.Critical/1000)
}

// meleeGap is how many melee hits p swings at its swing interval (a bow's
// shots each waiting the bow's reuse) in the time a's reuse leaves after
// its cast (period less castTime), counted
// fractionally: 0 for a melee hit, a magic skill, or a skill whose cast
// time is at least its scaled reuse. The kits end every rotation in melee,
// so a fighter swings its weapon while the skill is on reuse.
func meleeGap(p Profile, a Attack) float64 {
	if a.Magic || a.Power == 0 {
		return 0
	}
	gap := castPeriod(p, a) - castTime(p, a)
	if gap <= 0 {
		return 0
	}
	return float64(gap) / float64(swingInterval(p))
}

// periodDamage is the expected damage p deals target in one period of a:
// one action of a (hitDamage), plus for a reuse-bound physical skill the
// melee hits that fit in its reuse gap (meleeGap), each weighed as a plain
// melee hit with a's shot.
func periodDamage(p Profile, a Attack, target Profile) float64 {
	d := hitDamage(p, a, target)
	if n := meleeGap(p, a); n > 0 {
		d += n * hitDamage(p, Attack{Shot: a.Shot}, target)
	}
	return d
}

// period is the time between two actions of a by p: a plain attack's
// swingInterval, a skill's castPeriod.
func period(p Profile, a Attack) time.Duration {
	if !a.Magic && a.Power == 0 {
		return swingInterval(p)
	}
	return castPeriod(p, a)
}

// actionsToKill is how many actions of a p needs on average to kill
// target, the melee hits in a physical skill's reuse gap helping
// (periodDamage); +Inf when they deal no damage.
func actionsToKill(p Profile, a Attack, target Profile) float64 {
	d := periodDamage(p, a, target)
	if d <= 0 {
		return math.Inf(1)
	}
	return target.MaxHP / d
}

// TimeToKill is how long p takes on average to kill target with a from
// full HP, counting fractional actions and the melee hits a physical
// skill's reuse leaves room for; a very long time when a deals no damage.
func TimeToKill(p Profile, a Attack, target Profile) time.Duration {
	return scale(period(p, a), actionsToKill(p, a, target))
}

// TimeToDie is how long monster takes on average to kill p from full HP
// with its melee hits.
func TimeToDie(p, monster Profile) time.Duration {
	return TimeToKill(monster, Attack{}, p)
}

// scale is d times n, never when that overflows or n is not finite.
func scale(d time.Duration, n float64) time.Duration {
	v := float64(d) * n
	if math.IsNaN(v) || v >= float64(never) {
		return never
	}
	return time.Duration(v)
}
