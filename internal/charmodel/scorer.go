package charmodel

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The stepped play (docs/composition.md "RS1"): one fight against one
// monster stepped cast by cast, which the rotation scorer compares a row's
// order with a greedy one on. Unlike play it has an order, reuse, MP,
// charges and an end at 0 HP. It is built from the same parts (hitDamage,
// castTime, castPeriod, effectLand) and changes nothing play or the PvP
// value compute. A cast holds what castTime says: its hit time and, after a
// hit time over launchSplitMin (410 ms), its cool time.

// Move is a skill a stepped fight may cast, with the gates it models on
// top of MP and charges. A zero gate is none.
type Move struct {
	Skill datapack.Skill
	// ID names the move in Played.Casts: moves of one ID are one skill, and
	// share its reuse and its damage over time.
	ID int32
	// MinTargetHP casts only while the target's HP percent is at least
	// that; MPAbove and MPBelow only with the caster's MP percent above or
	// under it.
	MinTargetHP, MPAbove, MPBelow int
	// Charges is the least force charges held the cast needs; ChargeToMax
	// casts only below the skill's MaxCharges.
	Charges     int
	ChargeToMax bool
	// Opener casts only as the fight's first attack, and even when it deals
	// no damage.
	Opener bool
	// Unshot casts the move without the fighter's shot: a spell of a
	// fighter with no spiritshot charged.
	Unshot bool
	// Leads marks the moves Lead may put before each other.
	Leads bool
}

// Order is how a stepped fight picks its next cast.
type Order int

const (
	// InOrder casts the first move of the list that may go.
	InOrder Order = iota
	// Greedy casts the move that may go with the most expected damage a
	// second of cast, and a move that only charges when none deals damage.
	Greedy
)

// Played is what a stepped fight took.
type Played struct {
	// Killed is false when the target outlives stepLimit; Time and MP are
	// then what was spent up to there.
	Killed bool
	Time   time.Duration
	MP     float64
	// Casts are the IDs of the moves cast, in order.
	Casts []int32
}

// stepLimit ends a fight that deals next to no damage.
const stepLimit = time.Hour

// dot is a damage over time running on the target: perSec until until.
type dot struct {
	perSec float64
	until  time.Duration
}

// stepFight is the state of one stepped fight.
type stepFight struct {
	f, target Fighter
	moves     []Move
	now       time.Duration
	hp, mp    float64
	charges   int
	// opened is set by the first cast of an Opener or of a move that deals
	// damage.
	opened bool
	// ready is when each move is off reuse, by move ID.
	ready map[int32]time.Duration
	// dots are the damage over time running, by skill ID.
	dots map[int32]dot
}

// StepFight steps f's fight against target from full HP and MP holding
// charges force charges, casting moves in order, until the target's HP is
// gone.
// Whenever it is free it casts; while no move may go it lands plain hits.
// Damage is the expected one. A cast is whole (#1605): the fight ends no
// sooner than the cast under way, which holds its caster, and its damage
// lands at once. Plain hits count by the share of them the target's HP
// needed (as TimeToKill counts fractional actions). A cast takes its MP
// when it starts and its reuse runs from then (server
// cast/controller.go); MP does not regenerate and no item reagent runs out.
func StepFight(f, target Fighter, moves []Move, charges int, order Order) Played {
	s := stepFight{
		f: f, target: target, moves: moves, charges: charges,
		hp: target.Profile.MaxHP, mp: f.Profile.MaxMP,
		ready: make(map[int32]time.Duration), dots: make(map[int32]dot),
	}
	var out Played
	swing := swingInterval(f.Profile)
	plain := hitDamage(f.Profile, Attack{Shot: f.Shot}, target.Profile)
	for s.hp > 0 && s.now < stepLimit {
		i := s.pick(order)
		if i < 0 {
			// Plain hits until a move comes off reuse or a swing is done.
			step := swing
			for _, at := range s.ready {
				if at > s.now {
					step = min(step, at-s.now)
				}
			}
			s.advance(step, plain*float64(step)/float64(swing), false)
			continue
		}
		m := s.moves[i]
		a := skillAttack(m.Skill, s.shot(m))
		period, take := castPeriod(f.Profile, a), castTime(f.Profile, a)
		if period <= 0 {
			period, take = swing, swing
		}
		cost := mpCost(m.Skill)
		s.mp -= cost
		out.MP += cost
		out.Casts = append(out.Casts, m.ID)
		s.ready[m.ID] = s.now + period
		damage, over := s.hit(m)
		s.opened = s.opened || m.Opener || damage > 0 || len(over) > 0
		s.advance(take, damage, true)
		if s.hp > 0 {
			for _, d := range over {
				s.dots[m.ID] = dot{perSec: d.perSec, until: s.now + d.lasts}
			}
		}
	}
	out.Killed, out.Time = s.hp <= 0, s.now
	return out
}

// Lead is the move a per-monster order casts first (#1605): of the moves
// with Leads after the first of them, the one that, moved before it
// (LeadWith), kills target in more than margin less time than the order of
// moves does, spending no more than budget MP; the fastest, the earlier one
// on a tie. -1 when none does.
func Lead(f, target Fighter, moves []Move, charges int, margin, budget float64) int {
	// first is -1 with no such move, and then no move passes the loop's test.
	first := slices.IndexFunc(moves, func(m Move) bool { return m.Leads })
	given := StepFight(f, target, moves, charges, InOrder)
	best, under := -1, time.Duration(float64(given.Time)*(1-margin))
	order := make([]Move, len(moves))
	for i := first + 1; i < len(moves); i++ {
		if !moves[i].Leads {
			continue
		}
		copy(order, moves)
		LeadWith(order, first, i)
		if p := StepFight(f, target, order, charges, InOrder); p.Killed && p.MP <= budget && p.Time < under {
			best, under = i, p.Time
		}
	}
	return best
}

// LeadWith moves list[i] to list[first], at or before it, those between
// each one place on.
func LeadWith[T any](list []T, first, i int) {
	lead := list[i]
	copy(list[first+1:i+1], list[first:i])
	list[first] = lead
}

// mpCost is the MP one cast of sk takes, up front and at the hit.
func mpCost(sk datapack.Skill) float64 {
	return float64(sk.MPInitialConsume + sk.MPConsume)
}

// pick is the move order casts now, -1 when none may go: one that deals
// damage or adds a charge.
func (s *stepFight) pick(order Order) int {
	best, bestRate, charger := -1, 0.0, -1
	for i, m := range s.moves {
		if !s.may(i) {
			continue
		}
		direct, over := s.damage(m, s.chargesAfter(m.Skill))
		deals, charges := direct > 0 || len(over) > 0, s.addsCharge(m.Skill)
		switch {
		case m.Opener:
			return i
		case !deals && !charges:
		case order == InOrder:
			return i
		case !deals:
			if charger < 0 {
				charger = i
			}
		default:
			worth := direct
			for _, d := range over {
				worth += d.perSec * d.lasts.Seconds()
				// Casting again only adds what outlasts the one running.
				if on := s.dots[m.ID]; on.until > s.now {
					worth -= on.perSec * (on.until - s.now).Seconds()
				}
			}
			take := castTime(s.f.Profile, skillAttack(m.Skill, s.shot(m)))
			if rate := worth / max(take, time.Millisecond).Seconds(); rate > bestRate {
				best, bestRate = i, rate
			}
		}
	}
	if best < 0 {
		return charger
	}
	return best
}

// addsCharge reports whether a cast of sk now adds a charge.
func (s *stepFight) addsCharge(sk datapack.Skill) bool {
	return sk.NumCharges > 0 && sk.MaxCharges > 0 && s.charges < sk.MaxCharges
}

// may reports whether move i is off reuse and passes its gates.
func (s *stepFight) may(i int) bool {
	m := s.moves[i]
	hp := 100 * s.hp / max(s.target.Profile.MaxHP, 1)
	mp := 100 * s.mp / max(s.f.Profile.MaxMP, 1)
	switch {
	case s.ready[m.ID] > s.now, s.mp < mpCost(m.Skill),
		m.MinTargetHP > 0 && hp < float64(m.MinTargetHP),
		m.MPAbove > 0 && mp <= float64(m.MPAbove),
		m.MPBelow > 0 && mp >= float64(m.MPBelow),
		s.charges < m.Charges,
		m.ChargeToMax && s.charges >= m.Skill.MaxCharges,
		m.Opener && s.opened,
		m.Skill.Charges.Min > 0 && (s.charges >= m.Skill.Charges.Min) == m.Skill.Charges.Not:
		return false
	}
	return true
}

// chargesAfter is the charges held once a cast of sk hits: a charging
// skill adds its NumCharges up to MaxCharges, any other spends them when
// that many are held (cast/controller.go Hit).
func (s *stepFight) chargesAfter(sk datapack.Skill) int {
	switch n := sk.NumCharges; {
	case n <= 0:
	case sk.MaxCharges > 0:
		if s.charges < sk.MaxCharges {
			return min(s.charges+n, sk.MaxCharges)
		}
	case s.charges >= n:
		return s.charges - n
	}
	return s.charges
}

// overTime is the expected damage over time a cast puts on the target.
type overTime struct {
	perSec float64
	lasts  time.Duration
}

// shot is what move m is cast with.
func (s *stepFight) shot(m Move) Shot {
	if m.Unshot {
		return NoShot
	}
	return s.f.Shot
}

// damage is the expected damage of one cast of move m, charges held after its
// hit: the direct hit of a damage skill, and its DamOverTime effects
// weighed by their land rate. A CHARGEDAM hit is scaled by .8 + .2 x
// (charges + NumCharges) with the charges left at the hit
// (handler/skill damage.go chargeDamHandler). A skill on the caster deals
// none.
func (s *stepFight) damage(m Move, charges int) (float64, []overTime) {
	sk := m.Skill
	if sk.Target == "SELF" {
		return 0, nil
	}
	direct := 0.0
	if damageTypes[typeKey(sk.Type)] && sk.Power > 0 {
		direct = hitDamage(s.f.Profile, skillAttack(sk, s.shot(m)), s.target.Profile)
		if typeKey(sk.Type) == "CHARGEDAM" {
			direct *= .8 + .2*float64(charges+sk.NumCharges)
		}
	}
	var over []overTime
	for _, e := range sk.Effects {
		if e.Name != "DamOverTime" || e.Time <= 0 {
			continue
		}
		every := time.Duration(e.Time) * time.Second
		over = append(over, overTime{
			perSec: effectLand(sk, e, s.f, s.target) / 100 * e.Value / every.Seconds(),
			lasts:  every * time.Duration(max(e.Count, 1)),
		})
	}
	return direct, over
}

// hit is the damage of a cast of move m now, its charges moved.
func (s *stepFight) hit(m Move) (float64, []overTime) {
	s.charges = s.chargesAfter(m.Skill)
	return s.damage(m, s.charges)
}

// advance moves the fight d on, with direct and the running damage over time
// in it. Where they take the target's HP the fight ends: after all of d with
// a cast under way (cast), else at the share of d the HP needed.
func (s *stepFight) advance(d time.Duration, direct float64, cast bool) {
	total := direct
	for _, on := range s.dots {
		if on.until > s.now {
			total += on.perSec * min(d, on.until-s.now).Seconds()
		}
	}
	if total >= s.hp {
		if !cast {
			d = time.Duration(float64(d) * s.hp / total)
		}
		s.now += d
		s.hp = 0
		return
	}
	s.hp -= total
	s.now += d
}
