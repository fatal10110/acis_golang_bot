package botclient

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Why a bot holds no spot (Status.NoSpot, #905).
const (
	noSpotFull     = "no spot: every spot of its level in reach is full"
	noSpotNone     = "no spot: none of its level in walking reach, none by a trip its adena pays"
	noSpotUnplaced = "no spot: not on the navigation"
	noSpotTown     = "no spot: town spell"
	noSpotPrep     = "no spot: preparing in town"
	noSpotMember   = "no spot: follows its party leader"
)

// noSpotLogEvery is how often logNoSpot repeats an unchanged reason at
// INFO; in between it logs at DEBUG. The pick itself runs once per
// spotRetry at most (retryAt).
const noSpotLogEvery = 10 * time.Minute

// claimFar is claimSpot's last fallback for a solo bot holding no spot
// (#905): nothing within Wander fits it, no trip its adena pays reaches
// one, and neither claimLower, claimStarter nor claimEarn claimed one. A
// level 4 mystic left in Gludio with a few hundred adena stood there for
// 13 hours: every spot of its level lies 90,000 units off or more, past
// Wander, and the teleport to the elven village costs 9,200. It walks
// instead to the spot within SpotPolicy.FarWalk in straight line, in its
// SCC, that fits it (spotFits), else under its level window (lowerFits),
// else a starter spot (starterMode, starterFits), the nearest walk
// (navDistance) first, under its cap, with every one of a kind full past
// it (SpotPolicy.Overflow). A spot under its level window is a fallback
// (spotVisit.lower), as claimLower's: the bot looks again every spotRetry
// for one of its level; a starter spot it keeps as claimStarter's. Dying on the way avoids the spot for
// SpotPolicy.DeathAvoid (diedAtSpot) and the repeated-death breaker bars
// what killed it, as at any spot. It reports whether the bot claimed one.
func (b *Brain) claimFar(here navPoint, now time.Time) bool {
	r, v, p := b.cfg.Spots, &b.spot, &b.persona.Spots
	if p.FarWalk <= 0 || p.FarWalk <= max(p.MaxTravel, p.Wander) {
		return false
	}
	starter := b.starterMode()
	// The tiers in order: its level, under its level window, a starter
	// spot.
	tiers := []func(*datapack.Spot, time.Time) bool{
		b.spotFits,
		b.lowerFits,
		func(s *datapack.Spot, now time.Time) bool { return starter && b.starterFits(s, now) },
	}
	for tier, fit := range tiers {
		cands := b.candsWithin(here, now, float64(p.FarWalk), fit)
		slices.SortStableFunc(cands, func(x, y spotCand) int { return cmp.Compare(x.d, y.d) })
		order := make([]int, len(cands))
		for k, c := range cands {
			order[k] = c.i
		}
		i, ok := r.claimN(order, 1)
		if !ok && p.Overflow {
			i, ok = r.claimOverN(order, 1)
		}
		if !ok {
			continue
		}
		b.trip.onward = 0
		b.leaveSpot()
		v.idx, v.held, v.lower, v.at = i, true, tier == 1, candAt(cands, i)
		sp := &r.spots[i]
		b.cfg.log.Info("spot: none in reach, walks to a far one",
			"spot", sp.Maker, "min", sp.MinLevel, "max", sp.MaxLevel, "level", b.world.Self.Level, "tier", tier, "walk", int(candWalk(cands, i)))
		return true
	}
	return false
}

// candWalk is the walk to candidate spot i.
func candWalk(cands []spotCand, i int) float64 {
	for _, c := range cands {
		if c.i == i {
			return c.d
		}
	}
	return 0
}

// logNoSpot records and logs why a solo bot's pick left it no spot
// (#905): every spot of its level in reach full (n candidates), none of
// its level in reach and no trip or fallback, or no place on the
// navigation (here nil). It logs at INFO when the reason changed or
// noSpotLogEvery passed since the last INFO line, else at DEBUG, with the
// bot's level, its adena and the persona's trip budget, so a bot standing
// in town says why.
func (b *Brain) logNoSpot(now time.Time, n int, here *navPoint) {
	v := &b.spot
	switch {
	case here == nil:
		v.why = noSpotUnplaced
	case n > 0:
		v.why = noSpotFull
	default:
		v.why = noSpotNone
	}
	level := slog.LevelDebug
	if v.why != v.logged || now.Sub(v.loggedAt) >= noSpotLogEvery {
		level, v.logged, v.loggedAt = slog.LevelInfo, v.why, now
	}
	var adena int32
	if it, ok := b.world.Inventory.ByTemplate(adenaID); ok {
		adena = it.Count
	}
	s := &b.world.Self
	b.cfg.log.Log(context.Background(), level, v.why,
		"level", s.Level, "class", s.ClassID, "adena", adena, "trip_max", b.persona.Travel.MaxPrice,
		"far_walk", b.persona.Spots.FarWalk, "retry", v.retryAt.Sub(now))
}

// spotWhy is why the bot holds no spot now, for Status.NoSpot (#905): ""
// while it farms one or travels to one, else the gate that holds it (a
// party member, a town spell, the town preparation) or its latest pick's
// reason (logNoSpot); "" while the earning mode gave up, which
// Status.Stuck reports.
func (b *Brain) spotWhy() string {
	if b.cfg.Spots == nil || b.spot.farming() || b.trip.v.active() || b.spot.earn.stuck {
		return ""
	}
	switch {
	case b.inBotParty() && !b.leading():
		return noSpotMember
	case b.rotates() && !b.rota.farm:
		return noSpotTown
	case b.prep.armed:
		return noSpotPrep
	}
	return b.spot.why
}
