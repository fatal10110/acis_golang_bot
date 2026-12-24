package botclient

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// preNuke reports whether bd gives the bot, a base mystic class playing a
// role, no attack it casts on its target at its level: a step that is no
// sustain step (sustainStep), the one rule spotAttack prices by. The orc
// mystic's row starts its nukes at 7 (Chill Flame, orcMystic.xml minLvl 7),
// so from 1 to 6 it melees with Training Gloves and fits no spot by the
// model (#777). The human, elven and dark mystics' rows nuke from 1 (Wind
// Strike) and a fighter melees by its row, so neither is pre-nuke. A
// profession is never pre-nuke: the healer professions' rows (Cleric,
// Bishop, Elven Oracle, Shillien Oracle and the rest) compile no attack at
// any level, in any role, and they pick spots by the model as before; nor is
// a bot with RoleNone, whose Build is the zero Build (CompileBuild).
func (b *Brain) preNuke(bd *Build) bool {
	class := b.world.Self.ClassID
	if parent, _ := datapack.ParentClass(class); parent >= 0 || bd.Role == RoleNone || !slices.Contains(mysticClasses, class) {
		return false
	}
	return !slices.ContainsFunc(bd.Kit.Rotation, func(st Step) bool { return st.Target == TargetEnemy && !sustainStep(st) })
}

// starterFits reports whether s may be a pre-nuke mystic's starter spot at
// now (claimStarter): spotFits by the level alone, packFits left out, with
// no pack a death taught it to pass over and nothing its repeated deaths bar
// (deathBars). The breaker's own bound (deathClears) still prices the spot,
// so after its deaths the model bars what it waived before.
func (b *Brain) starterFits(s *datapack.Spot, now time.Time) bool {
	self := &b.world.Self
	level := int(self.Level)
	return b.spotOpen(s, now) && b.persona.Spots.Fits(s, level) && !b.spot.pack.covers(s, level, self.RunSpeed, now) && !b.deathBars(s, now)
}

// claimStarter is pickSpot's fallback for a mystic its row gives no nuke at
// its level (preNuke, #777), with no death penalty, holding no spot, with no
// spot of its level that fits, no trip and no fallback under its level window
// (claimLower): its melee is priced, fails every starter spot by its row's
// margin and the bot would stand in town until its first nuke. It claims a
// spot of its level by the level alone (starterFits), the lowest monsters
// first as the earning mode's step 2 (lowestFirst), under its cap
// (claimTiers), with every one full past it as claimLower
// (SpotPolicy.Overflow), never one it avoids. The repeated-death breaker
// is the safety net (#773): its deaths there bar the spots its stats do not
// clear. A death penalty hands the bot to the earning mode (claimEarn)
// instead. It keeps the spot as any other until one fits by the model
// (pickSpot looks every spotRetry, overRisk) or it outlevels it. It reports
// whether the bot claimed one.
func (b *Brain) claimStarter(here navPoint, now time.Time) bool {
	return b.starterMode() && b.takeStarter(b.candsNear(here, now, b.starterFits))
}

// starterMode reports whether claimStarter looks for a starter spot: a
// pre-nuke mystic (preNuke) that holds no spot, with no death penalty by
// the server's word. Until the first EtcStatusUpdate the penalty is not
// known (deathPenaltyKnown): a UserInfo at entry comes before it, and a
// bot that claimed then would hold an ordinary spot under a penalty, which
// the earning mode never takes over (claimSpot claims an earning spot only
// for a bot holding none).
func (b *Brain) starterMode() bool {
	if s := &b.world.Self; b.spot.held || !s.deathPenaltyKnown || s.DeathPenalty > 0 {
		return false
	}
	bd := b.build()
	return b.preNuke(&bd)
}

// takeStarter claims the starter spot of cands (starterFits passed) as
// claimStarter says and reports whether it claimed one.
func (b *Brain) takeStarter(cands []spotCand) bool {
	r, v := b.cfg.Spots, &b.spot
	order := b.lowestFirst(cands)
	i, ok := r.ClaimTiers(order, 1)
	if !ok && b.persona.Spots.Overflow {
		i, ok = r.ClaimOverN(order, 1)
	}
	if !ok {
		return false
	}
	b.trip.onward = 0
	b.leaveSpot()
	v.idx, v.held, v.at, v.weight, v.tiered = i, true, candAt(cands, i), 1, false
	return true
}
