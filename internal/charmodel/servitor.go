package charmodel

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang/shared/skill/creaturestat"
	"github.com/fatal10110/acis_golang/shared/skill/statbonus"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// ServitorLive are the numbers PetInfo reports of a servitor that is out
// (docs/servitors.md section 1): its stats after its passives and buffs. A
// zero field is one not reported yet.
type ServitorLive struct {
	MaxHP, PAtk, PDef, PAtkSpd float64
}

// Servitor is a servitor's profile (docs/servitors.md section 3): its NPC
// template's (npcs/14000-14999.xml) final stats through the server's summon
// finals (servitorTemplate), with each number live reports in place of the
// template's.
func Servitor(template datapack.NPC, live ServitorLive) Profile {
	p := servitorTemplate(template)
	for _, f := range []struct {
		dst *float64
		v   float64
	}{{&p.MaxHP, live.MaxHP}, {&p.PAtk, live.PAtk}, {&p.PDef, live.PDef}, {&p.PAtkSpd, live.PAtkSpd}} {
		if f.v > 0 {
			*f.dst = f.v
		}
	}
	return p
}

// TimeWithServitor is how long a bot, killing target alone in t, and its
// servitor s with its melee take to kill it together: 1/(1/t + 1/T_s),
// T_s the servitor's TimeToKill (TimeTogether). A servitor that deals no
// damage leaves t; a bot that never kills it (t never) leaves the
// servitor's own time.
func TimeWithServitor(t time.Duration, s, target Profile) time.Duration {
	return TimeTogether(t, TimeToKill(s, Attack{}, target))
}

// servitorTemplate is n's final stats as a summon (skill/creaturestat),
// its template's passives (Combat.Passives) applied: a monster's but for what
// the server does otherwise for a summon, more accuracy and a critical rate
// DEX does not scale.
func servitorTemplate(n datapack.NPC) Profile {
	p, _, err := servitorFinals(n)
	if err != nil {
		return Profile{}
	}
	return p
}

// servitorFinals is servitorTemplate with what it leaves out, as monster's.
func servitorFinals(n datapack.NPC) (p Profile, unevaluated int, err error) {
	s := n.Combat
	summon, skipped, err := creaturestat.NewPlainSummon(creaturestat.SummonInput{
		Numbers: creaturestat.SummonNumbers{
			MaxHP: s.HP, PAtk: s.PAtk, PDef: s.PDef, MAtk: s.MAtk, MDef: s.MDef, CritRate: s.Crit,
		},
		Level: n.Level,
		STR:   statbonus.ClampIndex(s.STR), CON: statbonus.ClampIndex(s.CON), DEX: statbonus.ClampIndex(s.DEX),
		INT: statbonus.ClampIndex(s.INT), WIT: statbonus.ClampIndex(s.WIT), MEN: statbonus.ClampIndex(s.MEN),
		Passives: s.Passives,
	})
	if err != nil {
		return Profile{}, 0, err
	}
	c, f := summon.Chain, summon.Facts
	return Profile{
		MaxHP:    creaturestat.SummonMaxHP(c, f),
		PAtk:     creaturestat.SummonPAtk(c, f, nil),
		MAtk:     creaturestat.SummonMAtk(c, f, nil, nil),
		PAtkSpd:  math.Trunc(creaturestat.SummonAttackSpeed(c, f, s.AtkSpd, false)),
		MAtkSpd:  math.Trunc(creaturestat.SummonMagicAttackSpeed(c, f, false)),
		Critical: creaturestat.SummonCriticalRate(c, f, nil),
		Accuracy: math.Trunc(creaturestat.SummonAccuracy(c, f)),
		Evasion:  float64(creaturestat.SummonEvasion(c, f, nil)),
		PDef:     creaturestat.SummonPDef(c, f, nil),
		MDef:     creaturestat.SummonMDef(c, f, nil, nil),
		RunSpeed: creaturestat.SummonMoveSpeed(c, f, int(n.RunSpeed), 0, 0),
		BowReuse: s.BowReuse,
		Dual:     s.Dual,
	}, len(skipped), nil
}
