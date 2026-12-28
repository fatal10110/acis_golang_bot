package spots

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Day and night spots (docs/new-brain/day-night-spots.md). The server switches
// a day or night maker with a check it runs once a minute, so for switchLag
// after a change the old half may still stand and the new one not yet. The bots
// that farm the old half leave it over the switchSpread after that, each at its
// own instant: both together stay under the idle move-on (SpotPolicy.Idle).
const (
	switchLag    = time.Minute
	switchSpread = 2 * time.Minute
)

// halfOff reports whether sp's maker is switched off by the day or night at now
// (World.DayNight). False while the server's time is not known.
func (s *Spots) halfOff(sp *datapack.Spot, now time.Time) bool {
	if sp.Half == datapack.AllDay {
		return false
	}
	night, _, ok := s.w.DayNight(now)
	return ok && night != (sp.Half == datapack.NightOnly)
}

// switchedOff reports whether the bot gives back the spot it farms at now: its
// half was switched off switchLag and the bot's switchDelay ago. A spot an order
// put the bot on after that change (GoTo) stays until the next one.
func (s *Spots) switchedOff(now time.Time) bool {
	v := &s.visit
	if !s.halfOff(s.spotAt(v.idx), now) {
		return false
	}
	_, since, _ := s.w.DayNight(now)
	return since.After(v.ordered) && !now.Before(since.Add(switchLag+switchDelay(s.w.Self.ObjectID)))
}

// switchDelay is where in switchSpread the bot with object id leaves a
// switched-off spot: a multiplicative hash of the id, so ids handed out in a row
// or in a stride spread over the window. It draws nothing from the brain's rng.
func switchDelay(id int32) time.Duration {
	h := uint64(uint32(id) * 2654435761)
	return time.Duration(h*uint64(switchSpread/time.Millisecond)>>32) * time.Millisecond
}
