package spots

import (
	"context"
	"log/slog"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Why a bot holds no spot (Status.NoSpot, #905; spots_nospot.go). The reasons
// are the strings the status and the logs show, byte for byte the present
// brain's.
const (
	noSpotFull     = "no spot: every spot of its level in reach is full"
	noSpotNone     = "no spot: none of its level in walking reach, no trip its adena pays"
	noSpotUnfit    = "no spot: none on the map fits it by the model, none of its level in walking reach"
	noSpotUnplaced = "no spot: not on the navigation"
	noSpotWater    = "no spot: in water, no landing in reach"
	noSpotRoute    = "no spot: none of its level in walking reach, no trip its adena pays, every walk to a farther one passes aggressive monsters above its level"
	noSpotCutOff   = "no spot: cut off, no gatekeeper or spot reachable from where it stands"
)

// noSpotLogEvery is how often logNoSpot repeats an unchanged reason at INFO; in
// between it logs at DEBUG. The pick itself runs once per spotRetry at most
// (retryAt).
const noSpotLogEvery = 10 * time.Minute

// logNoSpot records and logs why a solo bot's pick left it no spot (#905): every
// spot of its level in reach full (n candidates), none of its level within
// Wander, no trip its adena and the persona pay toward one and every far walk to
// one unsafe (claimFar, #915), the same without the far walk, none on the map
// that fits it by the model (fitsNone: no trip at any price; an orc mystic
// before its nuke at 7 has its starter trip, so its reason is the adena), or no
// place on the navigation (here nil): in water, no landing within the walker's
// swim-out budget (#971), or off it. The home run left five level 4-7 mystics in
// Gludio, Dion and Schuttgart 13 hours on the second reason with nothing logged:
// every spot of their level 40,000 to 100,000 units off, the teleport toward one
// (Gludio to the elven village 9,200) past their adena, and the fields between
// full of aggressive monsters 10 to 15 levels above them (a level 1 elf walking
// out of Gludio died to the first, TestLiveTownStuck). It logs at INFO when the
// reason changed or noSpotLogEvery passed since the last INFO line, else at
// DEBUG, with the bot's level, class, adena and the persona's trip cap.
func (s *Spots) logNoSpot(now time.Time, n int, here *walk.NavPoint) {
	v := &s.visit
	switch {
	case here == nil && v.adrift:
		v.why = noSpotWater
	case here == nil:
		v.why = noSpotUnplaced
	case s.CutOff(now):
		v.why = noSpotCutOff
	case n > 0:
		v.why = noSpotFull
	case v.farUnsafe:
		v.why = noSpotRoute
	case s.fitsNone(now) && !s.StarterMode():
		v.why = noSpotUnfit
	default:
		v.why = noSpotNone
	}
	// The fleet bar is about to yield and run the pick again (pickSpot): the bot
	// has a spot after all, and this line would be false.
	if s.fleetRunsAgain() || s.routeRunsAgain() {
		return
	}
	level := slog.LevelDebug
	if v.why != v.logged || now.Sub(v.loggedAt) >= noSpotLogEvery {
		level, v.logged, v.loggedAt = slog.LevelInfo, v.why, now
	}
	self := &s.w.Self
	attrs := []any{"char_level", self.Level, "class", self.ClassID, "adena", view.Adena(s.w), "trip_max", s.p.Travel.MaxPrice, "retry", v.retryAt.Sub(now)}
	// The terms walk every spot of the map through the model: only for a line
	// that is written at INFO, once per reason and noSpotLogEvery.
	if level == slog.LevelInfo && here != nil {
		attrs = append(attrs, s.noSpotTerms(now)...)
	}
	s.logger().Log(context.Background(), level, v.why, attrs...)
}

// noSpotTerms are the log attributes that say which term of the fit refuses the
// spots (#1425): for the spots of the bot's level (SpotPolicy.Fits) and for those
// under its level window (lowerFits' level test), how many there are and how many
// each term refuses, counted apart, a spot refused by several counted by each:
// packFits (the model, own_model), packBound.covers (a pack a death taught it to
// pass over, own_covered) and deathBars (own_bars, the repeated-death breaker).
// Of the spots of its level, the one the model refuses least (the greatest die
// over margin times kill) with its kill, die and margin: the term that holds the
// bot off its own level, in numbers.
func (s *Spots) noSpotTerms(now time.Time) []any {
	defer s.closeFights(s.openFights(now))
	self := &s.w.Self
	level := int(self.Level)
	type terms struct{ spots, model, covered, bars int }
	var own, lower terms
	var best *datapack.Spot
	var bestRatio, bestKill, bestDie, bestMargin float64
	spots := s.registry().Spots()
	for i := range spots {
		sp := &spots[i]
		var t *terms
		switch {
		case !s.spotOpen(sp, now):
			continue
		case s.p.Spots.Fits(sp, level):
			t = &own
		case sp.MaxLevel < level-s.p.Spots.Above:
			t = &lower
		default:
			continue
		}
		t.spots++
		margin, kill, die, ok := s.packOdds(sp, now)
		if ok && die < margin*kill {
			t.model++
		}
		if s.visit.pack.covers(sp, level, self.RunSpeed, now) {
			t.covered++
		}
		if s.deathBars(sp, now) {
			t.bars++
		}
		if t == &own && ok && kill > 0 && margin > 0 {
			if ratio := die / (margin * kill); best == nil || ratio > bestRatio {
				best, bestRatio, bestKill, bestDie, bestMargin = sp, ratio, kill, die, margin
			}
		}
	}
	out := []any{
		"own_spots", own.spots, "own_model", own.model, "own_covered", own.covered, "own_bars", own.bars,
		"lower_spots", lower.spots, "lower_model", lower.model, "lower_covered", lower.covered, "lower_bars", lower.bars,
	}
	if best != nil {
		out = append(out, "best_spot", best.Maker, "best_kill", bestKill, "best_die", bestDie, "best_margin", bestMargin)
	}
	return out
}

// fitsNone reports whether no spot of the map fits the bot at now (spotFitsBand
// with the levels spotCands seeks, fitBand, or under its level window,
// lowerFits, whose trip the lower trip takes), wherever it lies: a trip, which
// takes the same fits, finds none at any price.
func (s *Spots) fitsNone(now time.Time) bool {
	lo, hi, _ := s.fitBand()
	spots := s.registry().Spots()
	for i := range spots {
		if s.spotFitsBand(&spots[i], lo, hi, now) || s.lowerFits(&spots[i], now) {
			return false
		}
	}
	return true
}

// Why is why the latest pick left the bot no spot (Status.NoSpot, #905): "" while
// it farmed one or the pick claimed one; the gates ahead of the pick (a party
// member, a town spell, the town preparation, a trip under way, the earning
// mode's give-up) are the status's to name. "" for a feature that is off.
func (s *Spots) Why() string {
	if !s.active() {
		return ""
	}
	return s.visit.why
}

// Stuck reports whether the earning mode gave up on the bot (Status.Stuck,
// "stuck: death penalty unaffordable"): false for a feature that is off.
func (s *Spots) Stuck() bool { return s.active() && s.visit.earn.stuck }
