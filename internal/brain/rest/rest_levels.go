package rest

// The MP levels of a rest, and the bot that needs none (rule "rest";
// docs/composition.md, FE2 "The levels"). It sends nothing of its own: the sit
// and stand toggles stay the rule's, one in flight at a time (kit.ToggleSettle).

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// restCover and restBand are Persona.RestCover and Persona.RestBand unset: the
// kills the MP of a rest should cover, and the percent points over the sit
// level it refills at least.
const (
	restCover = 2.0
	restBand  = 10
)

// levels are the MP percents of a rest by build bd: the bot sits under sit,
// its sit MP level and, for one that knows an attack of its rotation, its
// reserve at least; and stands at stand. priced is set by the decision that
// starts a rest of the rule's own, the one that asks what the next kills
// (neededStandMP) or a buffer's next rebuff (rebuffStandMP) take: there stand
// is what to keep in standMP, 0 for the build's level. Otherwise stand is the
// level the rest under way was started with, and the build's for one that kept
// none, among them one another rule started (the craft steps).
func (r *Rest) levels(bd *facts.Build, now time.Time, priced bool) (sit, stand int) {
	p := bd.Thresholds
	sit = p.SitMP
	if r.townLife() && !r.kept() {
		// The town spell has no fight to keep an MP reserve for, and the
		// bot standing refills in minutes what a sit would in a few less:
		// it sits only under its sit level and stands restBand over it. A
		// rest another rule set (the crafter's) keeps the build's levels:
		// it stands where the recipe's MP is. Nothing is kept in standMP
		// (priced): a rest under way when the spell ends stands at the
		// build's level, not at the reserve the spell's level was under.
		if priced {
			return sit, 0
		}
		return sit, min(sit+restBand, max(p.StandMP, sit))
	}
	if r.knowsAttackSkill(bd) {
		sit = max(sit, p.MPReserve)
	}
	switch {
	case priced && r.restsForRebuff():
		return sit, r.rebuffStandMP(bd, sit, now)
	case priced:
		return sit, r.neededStandMP(bd, sit, now)
	case r.standMP != 0:
		// A sit level risen since the start is never stood under.
		return sit, max(r.standMP, sit)
	}
	return sit, max(p.StandMP, sit)
}

// kept reports whether the rest under way is one another rule set (holdKept):
// the crafter's, which the rule only keeps.
func (r *Rest) kept() bool {
	return r.resting && (r.holds == 0 || r.holds&holdKept != 0)
}

// knowsAttackSkill reports whether the character knows one of its rotation's
// skills, an active one. Combat's KnowsAttackSkill answers the same, but false
// with combat off: a persona that names rest and not combat still sits under
// its reserve.
func (r *Rest) knowsAttackSkill(bd *facts.Build) bool {
	for _, st := range bd.Kit.Rotation {
		if s, ok := r.w.Skills[st.Skill]; ok && !s.Passive {
			return true
		}
	}
	return false
}

// hops reports whether the persona hops between towns: it names the feature
// and its policy sets a spell between hops (TownPolicy.HopMax). The persona is
// read, not the set the brain wired: a brain without townhops answers by the
// farm spell's off answer.
func (r *Rest) hops() bool {
	return r.p.Has(botclient.FeatureTownHops) && r.p.Town.HopMax > 0
}

// townLife reports whether the bot lives in town now: a persona that hops
// between towns with no farming spots, or a rotating one in its town spell.
// A rotating bot stays in its town spell while townhops is off (FarmSpell).
func (r *Rest) townLife() bool {
	if !r.hops() {
		return false
	}
	if r.cfg == nil || r.cfg.Spots == nil {
		return true
	}
	rotates := r.p.Town.StayMax > 0 && !view.Workshops(r.p, r.cfg.Travel)
	return rotates && !(r.hooks.FarmSpell != nil && r.hooks.FarmSpell())
}

// neededStandMP is the MP percent a rest starting now stands at, sit its sit
// level: the MP reserve plus what RestCover kills at the spot held take
// (charmodel.Fight.MP), at least RestBand points over sit and never above the
// build's level. 0, the build's level, unless restsOnNeed, and with no spot
// held (a party member, a walker, a bot beside a spot) or nothing to judge a
// fight there by.
func (r *Rest) neededStandMP(bd *facts.Build, sit int, now time.Time) int {
	if !r.restsOnNeed() || r.w.Self.MaxMP <= 0 {
		return 0
	}
	in, ok := r.heldFight(bd, now)
	if !ok {
		return 0
	}
	f, ok := charmodel.PackFight(in)
	if !ok {
		return 0
	}
	cover := r.p.RestCover
	if cover <= 0 {
		cover = restCover
	}
	return r.boundStandMP(bd, sit, f.MP*cover)
}

// rebuffStandMP is the MP percent a buffer's rest starting now stands at, sit
// its sit level: the MP reserve plus one round of its rebuffs (RebuffCost),
// bounded as boundStandMP has it. 0, the build's level, for a round with
// nothing in it or one that cannot be priced.
func (r *Rest) rebuffStandMP(bd *facts.Build, sit int, now time.Time) int {
	if r.hooks.RebuffCost == nil {
		return 0
	}
	cost, ok := r.hooks.RebuffCost(bd.Kit.Buffs, now)
	if !ok || cost == 0 || r.w.Self.MaxMP <= 0 {
		return 0
	}
	return r.boundStandMP(bd, sit, float64(cost))
}

// boundStandMP is the stand percent of a rest that is to hold mp over the
// build's MP reserve: at least RestBand points over sit and never above the
// build's level. The bot's maximum MP is known.
func (r *Rest) boundStandMP(bd *facts.Build, sit int, mp float64) int {
	band := r.p.RestBand
	if band <= 0 {
		band = restBand
	}
	need := max(bd.Thresholds.MPReserve, 0) + int(math.Ceil(mp*100/float64(r.w.Self.MaxMP)))
	return min(max(bd.Thresholds.StandMP, sit), max(sit+band, need))
}

// winsByPlainHit reports whether the bot needs no MP for its kills: with
// RestPlainHit (and restsByFight), the plain hit wins at its spot
// (plainHitFight).
func (r *Rest) winsByPlainHit(bd *facts.Build, now time.Time) bool {
	if !r.p.RestPlainHit || !r.restsByFight() {
		return false
	}
	_, _, ok := r.plainHitFight(bd, now)
	return ok
}

// plainHitFight is the fight at the spot the bot holds judged with no kill
// step, and what it was judged from: ok when the bot's kit hits with MP under
// the reserve (MeleePolicy.Allows) and that fight passes its spot margin.
// Unlike packFits, a fight nothing judges is no win: the bot then rests as
// before.
func (r *Rest) plainHitFight(bd *facts.Build, now time.Time) (charmodel.Fight, charmodel.FightInput, bool) {
	if !bd.Kit.Melee.Allows(true, !r.w.Party.In()) {
		return charmodel.Fight{}, charmodel.FightInput{}, false
	}
	in, ok := r.heldFight(bd, now)
	if !ok {
		return charmodel.Fight{}, in, false
	}
	in.Step = charmodel.Attack{}
	f, ok := charmodel.PackFight(in)
	return f, in, ok && f.Kill > 0 && f.Die >= in.Margin*f.Kill
}

// heldFight is the fight a rest is judged by: at the spot the bot holds,
// wherever it stands, by its margin there and with the potions, crew and
// level it has at now (Spots.SpotInput). Not ok with no spot held (a party
// member, a walker, a bot beside a spot) or no margin to judge it by.
func (r *Rest) heldFight(bd *facts.Build, now time.Time) (charmodel.FightInput, bool) {
	farm := r.spots.Farm()
	if !farm.Held {
		return charmodel.FightInput{}, false
	}
	spot := r.spots.Spot(farm.Spot)
	if spot == nil {
		return charmodel.FightInput{}, false
	}
	margin := r.spots.FitMargin(bd, spot)
	if margin <= 0 {
		return charmodel.FightInput{}, false
	}
	return r.spots.SpotInput(spot, bd, margin, r.crew(now)), true
}

// crew is the bot members present in the party the bot leads (party's
// partyCrew, which spots reads through its hook too): none while party is off.
func (r *Rest) crew(now time.Time) spots.Crew {
	if h := r.spots.Hooks(); h != nil && h.Crew != nil {
		return h.Crew(now)
	}
	return spots.Crew{}
}

// restsOnNeed reports whether the persona's rests stand on need: RestOnNeed
// and restsByFight.
func (r *Rest) restsOnNeed() bool {
	return r.p.RestOnNeed && r.restsByFight()
}

// restsByFight reports whether the persona's rests may be judged by its
// fights (FE2 "Scope"): a damage dealer whose rest levels are open
// (Persona.OpenRestLevels).
func (r *Rest) restsByFight() bool {
	return r.p.Role == botclient.RoleDamage && r.p.OpenRestLevels()
}

// restsForRebuff reports whether the persona's rests stand on the next rebuff:
// RestForRebuff, for a support bot whose kit puts a buff on other members
// (BuffsMembers) and whose rest levels are open (OpenRestLevels).
func (r *Rest) restsForRebuff() bool {
	p := r.p
	return p.RestForRebuff && p.Role == botclient.RoleSupport && p.OpenRestLevels() &&
		r.hooks.BuffsMembers != nil && r.hooks.BuffsMembers()
}
