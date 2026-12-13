package charmodel

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang/shared/skill/formulas"
	"github.com/fatal10110/acis_golang/shared/skill/statbonus"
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
	// HitTime and Reuse are the skill's base cast time and reuse delay,
	// before the attack or cast speed scales them.
	HitTime, Reuse time.Duration
	// MPCost is the MP one cast takes.
	MPCost float64
	Shot   Shot
	// Blow marks a physical skill of type BLOW (Deadly Blow, Backstab): it
	// lands on a roll of LandRate and the caster's DEX (BlowLandRate) and
	// deals BlowDamage when it does.
	Blow bool
	// LandRate is a blow's baseLandRate; CritRate is a physical skill's
	// (PDAM or BLOW) baseCritRate, the base of the critical STR scales
	// (SkillCritRate). Both are 0 for none.
	LandRate, CritRate float64
}

// never is the time a fight that deals no damage takes.
const never = time.Duration(math.MaxInt64)

// PhysicalDamage is a melee hit's damage (formulas.PhysicalAttackDamage)
// without the random, position, race and elemental factors: pAtk*77/pDef,
// doubled by a soulshot, at least 1; 0 for a profile of no P.Atk, which the
// fight model reads as an attacker that does not attack.
func PhysicalDamage(pAtk, pDef float64, soulshot bool) float64 {
	return formulas.PhysicalAttackDamage(formulas.PhysicalAttackInput{
		AttackPower: pAtk, Defence: max(pDef, 1), SoulShot: soulshot, NoDamage: pAtk <= 0,
		PosMul: 1, ElementalMul: 1, RandomMul: 1, RaceMul: 1, WeaponVulnMul: 1, PvPMul: 1,
	})
}

// PhysicalSkillDamage is a physical skill's damage
// (formulas.PhysicalSkillDamage), without the same factors.
func PhysicalSkillDamage(pAtk, power, pDef float64, soulshot bool) float64 {
	return formulas.PhysicalSkillDamage(formulas.PhysicalSkillInput{
		AttackPower: pAtk, SkillPower: power, Defence: max(pDef, 1), SoulShot: soulshot,
		ElementalMul: 1, RandomMul: 1, RaceMul: 1, WeaponVulnMul: 1, PvPMul: 1,
	})
}

// BlowDamage is a landed blow's damage (formulas.BlowDamage) on a monster,
// before its own critical. The random factor averages 1, and the critical
// damage and position factors are 1 from the front with no buff or toggle
// the model leaves out.
func BlowDamage(pAtk, power, pDef float64, soulshot bool) float64 {
	return blowDamage(pAtk, power, pDef, soulshot, false, 1)
}

// blowDamage is BlowDamage, on a player when pvp with the PvP bonus mul.
func blowDamage(pAtk, power, pDef float64, soulshot, pvp bool, mul float64) float64 {
	return formulas.BlowDamage(formulas.BlowInput{
		AttackPower: pAtk, SkillPower: power, Defence: max(pDef, 1), SoulShot: soulshot, IsPvP: pvp, PvPMul: mul,
		RandomMul: 1, PosMul: 1, CritDamageMul: 1, CritDamagePosMul: 1, CritVulnMul: 1, DaggerVulnMul: 1,
	})
}

// BlowLandRate is the per mille chance a blow of base rate base lands for
// a caster of DEX dex (formulas.BlowSucceeds, which only rolls it) from the
// target's front, where a monster fighting the caster faces it:
// base*2*DEXBonus(dex), at most 800; 0 for a base of 0.
func BlowLandRate(base float64, dex int) float64 {
	return min(base*2*statbonus.DEXBonus[statbonus.ClampIndex(dex)], 800)
}

// SkillCritRate is the per mille chance a physical skill of base critical
// rate base crits for a caster of STR str (creature/formula.go
// PhysicalSkillCrit), doubling its damage: base*10*STRBonus(str), at most
// 1000; 0 for a base of 0.
func SkillCritRate(base float64, str int) float64 {
	return min(max(base, 0)*10*statbonus.STRBonus[statbonus.ClampIndex(str)], 1000)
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

// bowReuseSpeedBase is the attack speed at which a bow's reuse runs
// unscaled (attack/controller.go bowReuseSpeedBase).
const bowReuseSpeedBase = 345

// swingInterval is the time between two plain attacks of p
// (attack/controller.go DoAttack): the next attack starts when the swing
// finishes (ai/player.go PlayerAttack.FinishedAttack). A one-hit swing
// finishes at its AttackInterval; a dual swing lands its two hits a
// quarter of the attack time apart and finishes a quarter after the
// second, each quarter whole milliseconds rounded down:
// 3*floor(floor(ms/2)/2). A bow shot waits its reuse after it, scaled by
// attack speed (scaledBowReuse: reuse*345/speed, the speed in whole
// points).
func swingInterval(p Profile) time.Duration {
	d := AttackInterval(p.PAtkSpd)
	if p.Dual {
		d = 3 * (d / time.Millisecond / 2 / 2) * time.Millisecond
	}
	if p.BowReuse > 0 {
		d += time.Duration(int64(p.BowReuse) * bowReuseSpeedBase / int64(max(int(p.PAtkSpd), 1)))
	}
	return d
}

// castPeriod is the time between two casts of a: its cast time (castTime)
// and its reuse scaled by the speed that times it, whichever is longer.
func castPeriod(p Profile, a Attack) time.Duration {
	reuse := int64(float64(a.Reuse.Milliseconds()) * (formulas.AttackSpeedBase / castSpeed(p, a)))
	return max(castTime(p, a), time.Duration(reuse)*time.Millisecond)
}

// castTime is how long one cast of a takes (cast/controller.go buildPlan:
// formulas.AtkSpd, a cast time of 500 ms or more held to 500, a spiritshot
// cutting a magic cast to 70 %).
func castTime(p Profile, a Attack) time.Duration {
	hitMs := a.HitTime.Milliseconds()
	speed := whole(castSpeed(p, a))
	hit := int64(formulas.AtkSpd(a.Magic, speed, speed, float64(hitMs)))
	if a.Magic && a.Shot != NoShot {
		hit = int64(float64(hit) * 0.7)
	}
	if hitMs >= 500 && hit < 500 {
		hit = 500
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
// nothing).
func hitDamage(p Profile, a Attack, target Profile) float64 {
	switch {
	case a.Magic:
		return MagicDamage(p.MAtk, target.MDef, a.Power, a.Shot)
	case a.Blow:
		d := BlowDamage(p.PAtk, a.Power, target.PDef, a.Shot != NoShot)
		return d * BlowLandRate(a.LandRate, p.DEX) / 1000 * (1 + SkillCritRate(a.CritRate, p.STR)/1000)
	case a.Power > 0:
		return PhysicalSkillDamage(p.PAtk, a.Power, target.PDef, a.Shot != NoShot) * (1 + SkillCritRate(a.CritRate, p.STR)/1000)
	}
	d := PhysicalDamage(p.PAtk, target.PDef, a.Shot != NoShot)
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
