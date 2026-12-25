package spots

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The fleet bar (#1564): a spot whose stays ended in deaths of several bots for
// next to no kills is barred to the claims of every bot of the process
// (botclient.SpotRegistry.FleetBar) for as long as the evidence holds, then
// tried again by few (the registry's probe). It joins the repeated-death
// breaker's bar (deathBars), so every claim the breaker bars honours it: a spot
// of the bot's level, a fallback under it, the far walk, a starter spot and the
// demand hunt. The present brain never reads it (PQ11).

const (
	// fleetMemoFor is how long the answer to "does any other spot fit" holds: the
	// answer scans the map through the model, and a bot with nothing else asks
	// at every tick of its rule.
	fleetMemoFor = 10 * time.Second
	// Names of the lines logged once a spot (SpotRegistry.FleetNoted).
	fleetPick   = "pick"
	fleetDemand = "demand"
	fleetYield  = "yield"
)

// fleetMemo is the answer of fleetOthers: whether a spot fits the bot with the
// fleet bar on, at at. busy is set while the answer is being found: the fits it
// asks meet the bar again, and take it as on.
type fleetMemo struct {
	at    time.Time
	other bool
	set   bool
	busy  bool
}

// fleetBars reports whether the fleet bar bars sp to the bot at now, and says so
// once a spot, as via (fleetPick for a claim, fleetDemand for a demand hunt or
// a drive). It never bars the spot the bot holds or farms beside: a claim held
// is the breaker's to give up, and never one that would leave the bot with no
// spot at all: the bar yields while no other spot fits the bot (fleetOthers), as
// it has one today.
func (s *Spots) fleetBars(sp *datapack.Spot, now time.Time, via string) bool {
	if !s.active() || s.registry() == nil || sp == nil {
		return false
	}
	r, v := s.registry(), &s.visit
	holds := v.farming() && v.idx >= 0 && v.idx < r.Len() && r.Spots()[v.idx].Maker == sp.Maker
	fv := r.FleetBar(sp, s.w.Self.Level, holds, now)
	if !fv.Barred {
		return false
	}
	if !s.fleetOthers(now) {
		if r.FleetNoted(sp.Maker, fleetYield) {
			s.logger().Info("spots: fleet bar yields, no other spot fits the bot", "spot", sp.Maker, "char_level", s.w.Self.Level,
				"deaths", fv.Deaths, "bots", fv.Bots, "stays", fv.Stays, "kills", fv.Kills)
		}
		return false
	}
	if r.FleetNoted(sp.Maker, via) {
		s.logger().Info("spots: fleet bar", "spot", sp.Maker, "via", via, "char_level", s.w.Self.Level,
			"deaths", fv.Deaths, "bots", fv.Bots, "stays", fv.Stays, "kills", fv.Kills, "killer", fv.Killer, "probe", fv.Probe,
			"window", botclient.FleetWindow)
	}
	return true
}

// fleetOthers reports whether any spot fits the bot at now with the fleet bar
// on, as fitsNone asks of the whole map (a spot of its band, one under its level
// window, a starter spot of a pre-nuke mystic): the answer holds for
// fleetMemoFor. While it is being found, a barred spot asked of is barred.
func (s *Spots) fleetOthers(now time.Time) bool {
	m := &s.visit.fleet
	if m.busy {
		return true
	}
	if d := now.Sub(m.at); m.set && d >= 0 && d < fleetMemoFor {
		return m.other
	}
	m.busy = true
	defer func() { m.busy = false }()
	defer s.closeFights(s.openFights(now))
	lo, hi, _ := s.fitBand()
	starter := s.StarterMode()
	other := false
	spots := s.registry().Spots()
	for i := range spots {
		sp := &spots[i]
		if s.spotFitsBand(sp, lo, hi, now) || s.lowerFits(sp, now) || starter && s.StarterFits(sp, now) {
			other = true
			break
		}
	}
	m.at, m.other, m.set = now, other, true
	return other
}
