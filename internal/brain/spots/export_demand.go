package spots

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// What the market's demand hunt reads and writes of the spot that stays private here
// (docs/new-brain/demand.md): whether the bot spoils, the candidate scans, the deaths'
// bar, and the claim of a demand party's hunt spot. Each is nil-safe: a feature that is
// off answers none.

// Spoils reports whether the bot spoils the monsters it fights (spoilsKills). Off: false.
func (s *Spots) Spoils() bool {
	if !s.active() {
		return false
	}
	_, ok := s.spoilsKills()
	return ok
}

// CandsNear are the spots fit passes standing at here, asking the cheap checks first
// (candsNear). Off: none.
func (s *Spots) CandsNear(here walk.NavPoint, now time.Time, fit func(*datapack.Spot, time.Time) bool) []Cand {
	if !s.active() || s.registry() == nil {
		return nil
	}
	return s.candsNear(here, now, fit)
}

// CandsWhere are the spots fit passes, asking fit of every spot the bot does not hold or
// avoid whatever its distance (candsWhere). Off: none.
func (s *Spots) CandsWhere(here walk.NavPoint, now time.Time, fit func(*datapack.Spot, time.Time) bool) []Cand {
	if !s.active() || s.registry() == nil {
		return nil
	}
	return s.candsWhere(here, now, fit)
}

// DeathBars reports whether the repeated-death breaker bars sp at now (deathBars), or the
// fleet's record does (fleetBars): a demand hunt or a drive to a barred spot says so once a
// spot. Off: false.
func (s *Spots) DeathBars(sp *datapack.Spot, now time.Time) bool {
	return s.active() && s.barsVia(sp, now, fleetDemand)
}

// TakeHunt makes spot i, which the caller claimed in the registry for weight places, the
// spot the bot holds, walking to at, and reports whether it did. The walk there is asked as
// any claim's is (routeKeeps): refused, the claim is given back, the spot the bot holds stays
// and the spot is avoided. Else the path a trip was on ends, the spot held before goes back
// with its want claims, and the new one is held (claimHuntSpot's tail). Off: false.
func (s *Spots) TakeHunt(i int, at Point, weight int) bool {
	if !s.active() {
		return false
	}
	// No pick runs here: the walk is asked at the clock's time, which its day or night,
	// and the avoid of a refusal, turn on.
	if s.clock != nil {
		s.visit.route.now = s.clock.Now()
	}
	if !s.routeKeeps(i, weight, "hunt", false) {
		return false
	}
	s.endOnward()
	s.leaveSpot()
	v := &s.visit
	v.idx, v.held, v.at, v.weight = i, true, at, weight
	return true
}

// DemandFits reports whether lower demand spot sp fits the bot at now: it passes lowerFits,
// which the fallback of #1425 keeps as it is, the pack read as demandReading (readOdds):
// the neighbors and their privates count, and the mean reading leaves the bot demandKills
// kills (demandLasts). Off: false.
func (s *Spots) DemandFits(sp *datapack.Spot, now time.Time) bool {
	return s.active() && sp != nil && s.lowerFits(sp, now) && s.readFits(sp, now) && s.demandLasts(sp, now)
}

// DemandReadFits reports whether sp still passes the reading of DemandFits at now: what a
// lower demand spot held by a bot that takes its demand near its level is judged by
// (#1501), and what the recipe drive asks of its hunt's spot. Neither asks demandLasts,
// which bounds a solo bot's new claim alone. Off: true.
func (s *Spots) DemandReadFits(sp *datapack.Spot, now time.Time) bool {
	return !s.active() || sp == nil || s.readFits(sp, now)
}
