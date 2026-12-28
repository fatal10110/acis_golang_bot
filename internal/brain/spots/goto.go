package spots

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// GoTo makes the farming spot named name (a spawnlist maker, in any case) the
// bot's spot, within the spot's cap, as an order to it does (orders; a "go" of
// the panel or of a GM's whisper): the claim it held goes back first (the
// registry's, the stay the outcome log records, the want claims), and the spot
// is held with weight 1 and walked to at once, and moved is true. It returns
// why it cannot: ErrNoSpots for a registry that is none (and for a feature that
// is off), ErrUnknownSpot, ErrSpotFull. A spot already held is no move: nil and
// not moved, and the order is recorded on it (a day or night change before the
// order no longer takes the spot).
func (s *Spots) GoTo(name string, now time.Time) (moved bool, err error) {
	if !s.active() {
		return false, botclient.ErrNoSpots
	}
	r := s.registry()
	if r == nil {
		return false, botclient.ErrNoSpots
	}
	i, ok := r.Index(name)
	switch {
	case !ok:
		return false, botclient.ErrUnknownSpot
	case s.visit.held && s.visit.idx == i:
		s.visit.ordered = now // no move, but the order stands (switchedOff)
		return false, nil
	}
	if _, ok := r.Claim([]int{i}); !ok {
		return false, botclient.ErrSpotFull
	}
	s.leaveSpot()
	v := &s.visit
	v.idx, v.held, v.at, v.retryAt, v.weight, v.ordered = i, true, s.SpotDest(i, now), now, 1, now
	s.routeNote(i, "go", now)
	return true, nil
}
