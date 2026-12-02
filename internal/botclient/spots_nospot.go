package botclient

import (
	"context"
	"log/slog"
	"time"
)

// Why a bot holds no spot (Status.NoSpot, #905).
const (
	noSpotFull     = "no spot: every spot of its level in reach is full"
	noSpotNone     = "no spot: none of its level in walking reach, no trip its adena pays"
	noSpotUnfit    = "no spot: none on the map fits it by the model, none of its level in walking reach"
	noSpotUnplaced = "no spot: not on the navigation"
	noSpotWater    = "no spot: in water, no landing in reach"
	noSpotTown     = "no spot: town spell"
	noSpotPrep     = "no spot: preparing in town"
	noSpotMember   = "no spot: follows its party leader"
	noSpotRoute    = "no spot: none of its level in walking reach, no trip its adena pays, every walk to a farther one passes aggressive monsters above its level"
)

// noSpotLogEvery is how often logNoSpot repeats an unchanged reason at
// INFO; in between it logs at DEBUG. The pick itself runs once per
// spotRetry at most (retryAt).
const noSpotLogEvery = 10 * time.Minute

// logNoSpot records and logs why a solo bot's pick left it no spot
// (#905): every spot of its level in reach full (n candidates), none of
// its level within Wander, no trip its adena and the persona pay toward
// one and every far walk to one unsafe (claimFar, #915), the same without
// the far walk, none on the map that fits it by the model (fitsNone: no
// trip at any price; an orc mystic before its nuke at 7 has its starter
// trip, starterTrip, so its reason is the adena), or no place on the
// navigation (here nil): in water, no landing within swimOutBudget (#971),
// or off it. The home run left five
// level 4-7 mystics in Gludio, Dion and Schuttgart 13 hours on the second
// reason with nothing logged: every spot of their level 40,000 to 100,000
// units off, the teleport toward one (Gludio to the elven village 9,200)
// past their adena, and the fields between full of aggressive monsters 10
// to 15 levels above them (a level 1 elf walking out of Gludio died to the
// first, TestLiveTownStuck). It logs at INFO when the reason changed or
// noSpotLogEvery passed since the last INFO line, else at DEBUG, with the
// bot's level, class, adena and the persona's trip cap.
func (b *Brain) logNoSpot(now time.Time, n int, here *navPoint) {
	v := &b.spot
	switch {
	case here == nil && v.adrift:
		v.why = noSpotWater
	case here == nil:
		v.why = noSpotUnplaced
	case n > 0:
		v.why = noSpotFull
	case v.farUnsafe:
		v.why = noSpotRoute
	case b.fitsNone(now) && !b.starterMode():
		v.why = noSpotUnfit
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
		"char_level", s.Level, "class", s.ClassID, "adena", adena, "trip_max", b.persona.Travel.MaxPrice, "retry", v.retryAt.Sub(now))
}

// fitsNone reports whether no spot of the map fits the bot at now
// (spotFitsBand with the levels spotCands seeks, fitBand), wherever it
// lies: planTrip, which takes the same fit, finds no trip at any price.
func (b *Brain) fitsNone(now time.Time) bool {
	r := b.cfg.Spots
	lo, hi, _ := b.fitBand()
	for i := range r.spots {
		if b.spotFitsBand(&r.spots[i], lo, hi, now) {
			return false
		}
	}
	return true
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

// hopFarms reports whether a rotating town bot (rotates) landing at at
// stands within Wander, in straight line, of a spot of its level
// (SpotPolicy.fits): the town hop takes it to no town its farming spells
// cannot farm from (#905), as a level 7 orc mystic hopped to Dion, 90,000
// units from the nearest, stood there for good. A bot that does not
// rotate farms nothing and hops anywhere.
func (b *Brain) hopFarms(at Point) bool {
	return !b.rotates() || b.farmsNear(at)
}
