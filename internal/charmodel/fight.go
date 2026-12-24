package charmodel

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The fight of a bot at a spot (docs/composition.md section 2, FE1): one
// monster after another, the whole pack on the bot.

// Fight is how one kill at a spot goes for a bot, on average over the pack.
// Times are in seconds.
type Fight struct {
	Kill   float64 // time to kill one monster, with the servitor and the crew
	Die    float64 // time the pack takes to kill the bot, at the margin given
	MP     float64 // the bot's MP one kill costs
	HPLost float64 // the bot's HP one kill costs, before potions and heals
}

// FightInput is what PackFight judges a fight by.
type FightInput struct {
	// Self is the bot's profile.
	Self Profile
	// Step is the skill the bot kills with, used on the monsters it kills
	// faster than the bot's melee does; the zero Attack for none.
	Step Attack
	// Unpriced is set when the bot fights with a skill the caller has no
	// numbers for, so its melee is no measure of its kills.
	Unpriced bool
	// Targets are the monsters the bot kills and Threats the ones that hit
	// it, each weighed by its spawn count.
	Targets, Threats []datapack.Mob
	// Minions are the escorts that fight beside the threats: each follows its
	// master and turns on the master's target, so a threat and its minions
	// hit the bot together. Each is weighed by the masters it escorts (its
	// count), and its damage adds to the threats' mean per threat instead of
	// entering it as one more threat.
	Minions []datapack.Mob
	// Neighbors are the aggressive monsters of other makers around the spot
	// (datapack.Spot.Neighbors), each kind weighed by how many of it a bot
	// there has about it on average. They are threats like the spot's own,
	// their damage entering the mean with their count, but the bot does not
	// choose to kill them: they are not targets, so they do not enter the
	// kill time.
	Neighbors []datapack.Neighbor
	// OwnShare is the share of the spot's own Threats and Minions a bot at
	// the spot has about it (datapack.Spot.OwnShare): their counts are the
	// spot's territory totals, the Neighbors' counts are local, and the mean
	// weighs both in the local unit by scaling the own counts by it. The
	// zero value is 1, the whole of them, which is the unit when there are
	// no Neighbors.
	OwnShare float64
	// NeighborPrivates are the minions of the Neighbors' monsters
	// (datapack.Spot.NeighborPrivates), each kind weighed by how many of it a
	// bot there has about it. They are read only by the readings that sum the
	// attackers (Reading above ReadMean); the mean leaves them out, as it
	// always has.
	NeighborPrivates []datapack.Neighbor
	// Reading is how the threats' damage is taken: the zero value is the
	// mean, the shipped reading. See Reading.
	Reading Reading
	// Margin is how many times the kill time the bot is to last, the time
	// its potions and heals have to restore HP in. Fights is how many fights
	// their totals are shared over, taken as at least 1.
	Margin, Fights float64
	// Servitor is the bot's servitor, nil for none.
	Servitor *Profile
	// Attackers are the crew members who add damage, Healers those who heal
	// the bot.
	Attackers []CrewAttacker
	Healers   []CrewHealer
	// PotionHP is the HP the carried healing potions restore in all,
	// PotionRate the HP a second the best of them restores.
	PotionHP, PotionRate float64
}

// Reading is how PackFight weighs the damage of the monsters that hit the
// bot.
type Reading int

const (
	// ReadMean is the shipped reading: the threats, the Neighbors among
	// them, are one pack, and the bot lasts against the mean damage rate of
	// its monsters, the Minions' on top of their masters'. A neighbor of the
	// same kind as the spot's own changes nothing in it, and the
	// NeighborPrivates are not in it.
	ReadMean Reading = iota
	// ReadAdded opts in to the neighbors as attackers beside the spot's own
	// pack: the damage of the spot's own pack, as the mean reads it, plus the
	// damage rate of every Neighbor and NeighborPrivates monster, each
	// weighed by its count. A spot with neither takes the numbers of
	// ReadMean. It also judges a spot with no threat of its own (its
	// monsters are passive): the monster the bot attacks there hits back, so
	// the own pack is one of the Targets at their mean hit rate, with the
	// neighbors and their privates on top.
	ReadAdded
	// ReadSum opts in to the sum of the expected attackers: as ReadAdded,
	// with the spot's own pack counted as the monsters of it a bot has about
	// it (the Threats' counts scaled by OwnShare), at least one.
	ReadSum
)

// CrewAttacker is a crew member who adds damage to the bot's.
type CrewAttacker struct {
	Profile Profile
	// Step is its skill, the zero Attack for melee alone.
	Step Attack
}

// CrewHealer is a crew member who heals the bot.
type CrewHealer struct {
	Profile Profile
	Heals   []Heal
	// MP is the MP it has left.
	MP float64
}

// PackFight is how long the bot takes to kill one of in's targets and how
// long it lasts against its threats, and what one kill costs it.
//
// The bot kills each target with its melee or its Step, whichever is faster
// (TimeToKill), together with its servitor's melee (TimeWithServitor) and
// its Attackers, each with the faster of theirs (TimeTogether). The threats
// all hit the bot, its servitor and crew drawing none of them off
// (TimeToDie), with the Neighbors among them and their Minions' damage on
// top (the spot's own threats and minions weighed by OwnShare, in the
// Neighbors' unit), and it lasts its MaxHP plus what its potions and Healers restore in
// Margin kills (with the mean, the shipped Reading; ReadAdded and ReadSum sum
// the attackers instead, see Reading). MP counts the casts of Step that fit in the kill time of
// each target Step is faster on, fractionally, as TimeToKill counts
// actions. Regeneration is left out.
//
// Not ok when it cannot judge: Self has no P.Def, attack speed or HP (its
// stats are not in; a P.Atk of 0 is a stat all the same), in is Unpriced, or
// no target or no threat is a monster with HP and P.Def. With ReadAdded or
// ReadSum a spot with no threat of its own is judged: the bot attacks one of
// its Targets, which hits back at their mean hit rate, and the neighbors and
// their privates hit it too; not ok only with no target.
func PackFight(in FightInput) (Fight, bool) {
	self := in.Self
	if self.PDef <= 0 || self.PAtkSpd <= 0 || self.MaxHP <= 0 || in.Unpriced {
		return Fight{}, false
	}
	var targets, kill, mp, targetDps float64
	for i := range in.Targets {
		mob, cnt, ok := packMonster(&in.Targets[i])
		if !ok {
			continue
		}
		t, cast := TimeToKill(self, Attack{}, mob), false
		if st := TimeToKill(self, in.Step, mob); st < t {
			t, cast = st, true
		}
		if in.Servitor != nil {
			t = TimeWithServitor(t, *in.Servitor, mob)
		}
		t = timeWithAttackers(t, in.Attackers, mob)
		targets, kill = targets+cnt, kill+cnt*t.Seconds()
		targetDps += hitRate(self, mob, cnt)
		if p := period(self, in.Step); cast && p > 0 {
			mp += cnt * (float64(t) / float64(p)) * in.Step.MPCost
		}
	}
	own := in.OwnShare
	if own <= 0 {
		own = 1
	}
	// ownDps is the damage rate of the spot's own threats, minDps of the
	// Minions and nbDps of the Neighbors; dps is the mean's sum of them all.
	var threats, dps, ownDps, minDps, nbDps float64
	for i := range in.Threats {
		mob, cnt, ok := packMonster(&in.Threats[i])
		if !ok {
			continue
		}
		cnt *= own
		threats += cnt
		r := hitRate(self, mob, cnt)
		dps, ownDps = dps+r, ownDps+r
	}
	summed := in.Reading != ReadMean
	if targets == 0 || threats == 0 && !summed {
		return Fight{}, false
	}
	ownN := threats
	for i := range in.Neighbors {
		if mob, cnt, ok := neighborMonster(&in.Neighbors[i]); ok {
			threats += cnt
			r := hitRate(self, mob, cnt)
			dps, nbDps = dps+r, nbDps+r
		}
	}
	for i := range in.Minions {
		if mob, cnt, ok := packMonster(&in.Minions[i]); ok {
			r := hitRate(self, mob, cnt*own)
			dps, minDps = dps+r, minDps+r
		}
	}
	kill, mp = kill/targets, mp/targets
	if !summed {
		dps /= threats
	} else {
		for i := range in.NeighborPrivates {
			if mob, cnt, ok := neighborMonster(&in.NeighborPrivates[i]); ok {
				nbDps += hitRate(self, mob, cnt)
			}
		}
		// The spot's own pack: one monster of it with its minions at least,
		// the bot being at one of them, the mean's reading of it; ReadSum
		// weighs it by the monsters of it about the bot. A spot with no
		// threat of its own (its monsters are passive) has the monster the
		// bot attacks, which hits back: one of the targets, at their mean
		// hit rate, whatever the reading.
		dps = nbDps
		switch {
		case ownN > 0:
			perOwn := (ownDps + minDps) / ownN
			dps += perOwn
			if in.Reading == ReadSum {
				dps += perOwn * (max(1, ownN) - 1)
			}
		default:
			dps += targetDps / targets
		}
		if dps <= 0 {
			return Fight{}, false
		}
	}
	fights := max(1, in.Fights)
	d := in.Margin * kill
	hp := self.MaxHP + min(in.PotionHP/fights, in.PotionRate*d) + healed(in.Healers, d, fights)
	return Fight{Kill: kill, Die: hp / dps, MP: mp, HPLost: kill * dps}, true
}

// hitRate is the HP a second cnt monsters like mob take off the bot self: its
// MaxHP over the time one takes to kill it, cnt times (the product first, so
// the shipped mean keeps its bits).
func hitRate(self, mob Profile, cnt float64) float64 {
	return cnt * self.MaxHP / max(TimeToDie(self, mob).Seconds(), 1e-3)
}

// neighborMonster is n's final stats and its count; not ok for one with no
// count, HP or P.Def.
func neighborMonster(n *datapack.Neighbor) (Profile, float64, bool) {
	if n.Count <= 0 || n.Combat == nil || n.Combat.HP <= 0 || n.Combat.PDef <= 0 {
		return Profile{}, 0, false
	}
	return Monster(datapack.NPC{Level: n.Level, Combat: *n.Combat}), n.Count, true
}

// packMonster is m's final stats (Monster) and its spawn count; not ok for
// one with no spawn, HP or P.Def, which says nothing of a fight.
func packMonster(m *datapack.Mob) (Profile, float64, bool) {
	if m.Count <= 0 || m.Combat.HP <= 0 || m.Combat.PDef <= 0 {
		return Profile{}, 0, false
	}
	return Monster(datapack.NPC{Level: m.Level, Combat: m.Combat}), float64(m.Count), true
}

// timeWithAttackers is how long the bot, killing target in t, and the
// attackers take to kill it together, each with its melee or its skill,
// whichever is faster.
func timeWithAttackers(t time.Duration, attackers []CrewAttacker, target Profile) time.Duration {
	// t as it is with no attacker: TimeTogether of one time rounds it.
	if len(attackers) == 0 {
		return t
	}
	ts := []time.Duration{t}
	for _, a := range attackers {
		at := min(TimeToKill(a.Profile, Attack{}, target), TimeToKill(a.Profile, a.Step, target))
		ts = append(ts, at)
	}
	return TimeTogether(ts...)
}

// healed is the HP the healers restore on the bot in d seconds of one of
// fights fights: each its heal that restores most, one cast a HealPeriod,
// while the casts its MP pays for, shared over the fights, last.
func healed(healers []CrewHealer, d, fights float64) float64 {
	var hp float64
	for _, h := range healers {
		var best float64
		for _, heal := range h.Heals {
			period := HealPeriod(h.Profile, heal).Seconds()
			casts := math.Floor(h.MP/heal.MPCost) / fights
			if period > 0 {
				casts = min(casts, d/period)
			}
			best = max(best, casts*HealAmount(h.Profile, heal))
		}
		hp += best
	}
	return hp
}
