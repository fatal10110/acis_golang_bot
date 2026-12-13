package botclient

// The MP levels of a rest (rule "rest"; docs/composition.md, FE2 "The
// levels"). It sends nothing of its own: the sit and stand toggles stay rule
// rest's, one in flight at a time (toggleSettle).

import (
	"math"
	"time"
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
// starts a rest of the rule's own, the one that asks what the next kills take
// (neededStandMP): there stand is what to keep in restStand, 0 for the
// build's level. Otherwise stand is the level the rest under way was started
// with, and the build's for one that kept none, among them one another rule
// started (the craft steps).
func (b *Brain) restLevels(bd *Build, now time.Time, priced bool) (sit, stand int) {
	p := bd.Thresholds
	sit = p.SitMP
	if b.knowsAttackSkill() {
		sit = max(sit, p.MPReserve)
	}
	switch {
	case priced:
		return sit, b.neededStandMP(bd, sit, now)
	case b.restStand != 0:
		// A sit level risen since the start is never stood under.
		return sit, max(b.restStand, sit)
	}
	return sit, max(p.StandMP, sit)
}

// neededStandMP is the MP percent a rest starting now stands at, sit its sit
// level: the MP reserve plus what RestCover kills at the spot held take
// (charmodel.Fight.MP), at least RestBand points over sit and never above the
// build's level. 0, the build's level, unless restsOnNeed, and with no spot
// held (a party member, a walker, a bot beside a spot) or nothing to judge a
// fight there by.
func (b *Brain) neededStandMP(bd *Build, sit int, now time.Time) int {
	p, s := &b.persona, &b.world.Self
	if !b.restsOnNeed() || b.cfg.Spots == nil || !b.spot.held || s.MaxMP <= 0 {
		return 0
	}
	spot := &b.cfg.Spots.spots[b.spot.idx]
	margin := b.fitMargin(bd, spot)
	if margin <= 0 {
		return 0
	}
	c := b.partyCrew(now)
	f, ok := b.spotFight(spot, bd, margin, &c)
	if !ok {
		return 0
	}
	cover, band := p.RestCover, p.RestBand
	if cover <= 0 {
		cover = restCover
	}
	if band <= 0 {
		band = restBand
	}
	need := max(bd.Thresholds.MPReserve, 0) + int(math.Ceil(f.MP*cover*100/float64(s.MaxMP)))
	return min(max(bd.Thresholds.StandMP, sit), max(sit+band, need))
}

// restsOnNeed reports whether the persona's rests stand on need: RestOnNeed,
// for a damage dealer that fights no players (a bot starts a PvP hunt, a
// siege or an arena fight only above its row's stand levels, aboveStand) and
// names no sit or stand MP of its own, which would win.
func (b *Brain) restsOnNeed() bool {
	p := &b.persona
	pvp := &p.PvP
	return p.RestOnNeed && p.Role == RoleDamage && p.SitMP == 0 && p.StandMP == 0 &&
		!pvp.Hunt && !pvp.ForceAttack && !pvp.Arenas && !pvp.Siege
}
