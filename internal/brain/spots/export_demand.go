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

// DeathBars reports whether the repeated-death breaker bars sp at now (deathBars). Off:
// false.
func (s *Spots) DeathBars(sp *datapack.Spot, now time.Time) bool {
	return s.active() && s.deathBars(sp, now)
}

// TakeHunt makes spot i, which the caller claimed in the registry for weight places, the
// spot the bot holds, walking to at: the path a trip was on ends, the spot held before goes
// back with its want claims, and the new one is held (claimHuntSpot's tail). Off: nothing.
func (s *Spots) TakeHunt(i int, at Point, weight int) {
	if !s.active() {
		return
	}
	s.endOnward()
	s.leaveSpot()
	v := &s.visit
	v.idx, v.held, v.at, v.weight = i, true, at, weight
}
