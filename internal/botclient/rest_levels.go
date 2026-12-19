package botclient

// The MP levels of a rest, and the bot that needs none (rule "rest";
// docs/composition.md, FE2 "The levels"). It sends nothing of its own: the sit and stand toggles stay rule
// rest's, one in flight at a time (toggleSettle).

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// restCover and restBand are Persona.RestCover and Persona.RestBand unset: the
// kills the MP of a rest should cover, and the percent points over the sit
// level it refills at least.
const (
	restCover = 2.0
	restBand  = 10
)

// restLevels are the MP percents of a rest by build bd: the bot sits under
// sit, its sit MP level and, for one that knows an attack of its rotation, its
// reserve at least; and stands at stand. priced is set by the decision that
// starts a rest of the rule's own, the one that asks what the next kills
// (neededStandMP) or a buffer's next rebuff (rebuffStandMP) take: there stand
// is what to keep in restStand, 0 for the build's level. Otherwise stand is the
// level the rest under way was started with, and the build's for one that kept
// none, among them one another rule started (the craft steps).
func (b *Brain) restLevels(bd *Build, now time.Time, priced bool) (sit, stand int) {
	p := bd.Thresholds
	sit = p.SitMP
	if b.townLife() && !b.restKept() {
		// The town spell has no fight to keep an MP reserve for, and the
		// bot standing refills in minutes what a sit would in a few less:
		// it sits only under its sit level and stands restBand over it. A
		// rest another rule set (the crafter's) keeps the build's levels:
		// it stands where the recipe's MP is. Nothing is kept in restStand
		// (priced): a rest under way when the spell ends stands at the
		// build's level, not at the reserve the spell's level was under.
		if priced {
			return sit, 0
		}
		return sit, min(sit+restBand, max(p.StandMP, sit))
	}
	if b.knowsAttackSkill() {
		sit = max(sit, p.MPReserve)
	}
	switch {
	case priced && b.restsForRebuff():
		return sit, b.rebuffStandMP(bd, sit, now)
	case priced:
		return sit, b.neededStandMP(bd, sit, now)
	case b.restStand != 0:
		// A sit level risen since the start is never stood under.
		return sit, max(b.restStand, sit)
	}
	return sit, max(p.StandMP, sit)
}

// restKept reports whether the rest under way is one another rule set
// (restKept): the crafter's, which rule rest only keeps.
func (b *Brain) restKept() bool {
	return b.resting && (b.restFor == 0 || b.restFor&restKept != 0)
}

// neededStandMP is the MP percent a rest starting now stands at, sit its sit
// level: the MP reserve plus what RestCover kills at the spot held take
// (charmodel.Fight.MP), at least RestBand points over sit and never above the
// build's level. 0, the build's level, unless restsOnNeed, and with no spot
// held (a party member, a walker, a bot beside a spot) or nothing to judge a
// fight there by.
func (b *Brain) neededStandMP(bd *Build, sit int, now time.Time) int {
	p, s := &b.persona, &b.world.Self
	if !b.restsOnNeed() || s.MaxMP <= 0 {
		return 0
	}
	in, ok := b.heldFight(bd, now)
	if !ok {
		return 0
	}
	f, ok := charmodel.PackFight(in)
	if !ok {
		return 0
	}
	cover := p.RestCover
	if cover <= 0 {
		cover = restCover
	}
	return b.boundStandMP(bd, sit, f.MP*cover)
}

// rebuffStandMP is the MP percent a buffer's rest starting now stands at, sit
// its sit level: the MP reserve plus one round of its rebuffs (rebuffCost),
// bounded as boundStandMP has it. 0, the build's level, for a round with
// nothing in it or one that cannot be priced.
func (b *Brain) rebuffStandMP(bd *Build, sit int, now time.Time) int {
	cost, ok := b.rebuffCost(bd.Kit.Buffs, now)
	if !ok || cost == 0 || b.world.Self.MaxMP <= 0 {
		return 0
	}
	return b.boundStandMP(bd, sit, float64(cost))
}

// boundStandMP is the stand percent of a rest that is to hold mp over the
// build's MP reserve: at least RestBand points over sit and never above the
// build's level. The bot's maximum MP is known.
func (b *Brain) boundStandMP(bd *Build, sit int, mp float64) int {
	band := b.persona.RestBand
	if band <= 0 {
		band = restBand
	}
	need := max(bd.Thresholds.MPReserve, 0) + int(math.Ceil(mp*100/float64(b.world.Self.MaxMP)))
	return min(max(bd.Thresholds.StandMP, sit), max(sit+band, need))
}

// winsByPlainHit reports whether the bot needs no MP for its kills: with
// RestPlainHit (and restsByFight), the plain hit wins at its spot
// (plainHitFight).
func (b *Brain) winsByPlainHit(bd *Build, now time.Time) bool {
	if !b.persona.RestPlainHit || !b.restsByFight() {
		return false
	}
	_, _, ok := b.plainHitFight(bd, now)
	return ok
}

// plainHitFight is the fight at the spot the bot holds judged with no kill
// step, and what it was judged from: ok when the bot's kit hits with MP under
// the reserve (MeleePolicy.allows) and that fight passes its spot margin.
// Unlike packFits, a fight nothing judges is no win: the bot then rests as
// before.
func (b *Brain) plainHitFight(bd *Build, now time.Time) (charmodel.Fight, charmodel.FightInput, bool) {
	if !bd.Kit.Melee.Allows(true, !b.world.Party.In()) {
		return charmodel.Fight{}, charmodel.FightInput{}, false
	}
	in, ok := b.heldFight(bd, now)
	if !ok {
		return charmodel.Fight{}, in, false
	}
	in.Step = charmodel.Attack{}
	f, ok := charmodel.PackFight(in)
	return f, in, ok && f.Kill > 0 && f.Die >= in.Margin*f.Kill
}

// heldFight is the fight a rest is judged by: at the spot the bot holds,
// wherever it stands, by its margin there and with the potions, crew and
// level it has at now (spotInput). Not ok with no spot held (a party member,
// a walker, a bot beside a spot) or no margin to judge it by.
func (b *Brain) heldFight(bd *Build, now time.Time) (charmodel.FightInput, bool) {
	if b.cfg.Spots == nil || !b.spot.held {
		return charmodel.FightInput{}, false
	}
	spot := &b.cfg.Spots.spots[b.spot.idx]
	margin := b.fitMargin(bd, spot)
	if margin <= 0 {
		return charmodel.FightInput{}, false
	}
	c := b.partyCrew(now)
	return b.spotInput(spot, bd, margin, &c), true
}

// restsOnNeed reports whether the persona's rests stand on need: RestOnNeed
// and restsByFight.
func (b *Brain) restsOnNeed() bool {
	return b.persona.RestOnNeed && b.restsByFight()
}

// restsByFight reports whether the persona's rests may be judged by its
// fights (FE2 "Scope"): a damage dealer whose rest levels are open
// (openRestLevels).
func (b *Brain) restsByFight() bool {
	return b.persona.Role == RoleDamage && b.persona.OpenRestLevels()
}

// restsForRebuff reports whether the persona's rests stand on the next rebuff:
// RestForRebuff, for a support bot whose kit puts a buff on other members
// (buffsMembers) and whose rest levels are open (openRestLevels).
func (b *Brain) restsForRebuff() bool {
	p := &b.persona
	return p.RestForRebuff && p.Role == RoleSupport && p.OpenRestLevels() && b.buffsMembers()
}

// OpenRestLevels reports whether the persona leaves its rest levels to the
// rules that judge them: it fights no players (a bot starts a PvP hunt, a
// siege or an arena fight only above its row's stand levels, aboveStand) and
// names no sit or stand MP of its own, which would win.
func (p *Persona) OpenRestLevels() bool {
	pvp := &p.PvP
	return p.SitMP == 0 && p.StandMP == 0 && !pvp.Hunt && !pvp.ForceAttack && !pvp.Arenas && !pvp.Siege
}
