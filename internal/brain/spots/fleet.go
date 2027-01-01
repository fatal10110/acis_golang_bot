package spots

import (
	"slices"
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
	// Names of the lines logged once a spot (SpotRegistry.FleetNoted).
	fleetPick   = "pick"
	fleetDemand = "demand"
	fleetYield  = "yield"
	// fleetRefusedMax bounds the spots one pick remembers it refused: the log
	// lines name a few, a pick is not a census.
	fleetRefusedMax = 16
)

// fleetRefusal is a spot the bar refused to a pick, with the evidence it did on.
type fleetRefusal struct {
	maker string
	via   string
	v     botclient.FleetVerdict
}

// fleetPass is the fleet bar's state across one pick (pickSpot). The bar never
// leaves a bot with no spot where it has one today: a pick that the bar refused a
// spot in and that ended with the bot farming nothing, on no trip, runs again
// with the bar off (off), and the bar's lines are written once the pick is done,
// by what it came to. Owned by the bot's tick, like the rest of visit.
type fleetPass struct {
	// picking is set while pickSpot runs; a fit asked of outside it logs at once.
	picking bool
	// off is set on the second run: the bar refuses nothing.
	off     bool
	refused []fleetRefusal
}

// fleetBars reports whether the fleet bar bars sp to the bot at now. A demand
// hunt or a drive (via fleetDemand) to a barred spot says so once a spot. Every
// refusal during a pick is remembered (fleetPass): a fit's line is written by
// pickSpot when the pick is done, and any of them lets the pick yield. It never bars the spot the bot holds or farms beside: a claim held is the
// breaker's to give up.
func (s *Spots) fleetBars(sp *datapack.Spot, now time.Time, via string) bool {
	if !s.active() || s.registry() == nil || sp == nil || s.visit.fleet.off {
		return false
	}
	r, v := s.registry(), &s.visit
	holds := v.farming() && v.idx >= 0 && v.idx < r.Len() && r.Spots()[v.idx].Maker == sp.Maker
	fv := r.FleetBar(sp, s.w.Self.Level, holds, now)
	if !fv.Barred {
		return false
	}
	f := &v.fleet
	if f.picking && len(f.refused) < fleetRefusedMax && !slices.ContainsFunc(f.refused, func(x fleetRefusal) bool { return x.maker == sp.Maker && x.via == via }) {
		f.refused = append(f.refused, fleetRefusal{sp.Maker, via, fv})
	}
	// A demand hunt or a drive says so at once: the market's own check is not the
	// pick's to word; the yield (pickSpot) covers it all the same.
	if via != fleetPick || !f.picking {
		s.logFleet(sp.Maker, via, fv)
	}
	return true
}

// logFleet writes the line of kind about spot maker once a spot.
func (s *Spots) logFleet(maker, kind string, fv botclient.FleetVerdict) {
	if !s.registry().FleetNoted(maker, kind) {
		return
	}
	msg := "spots: fleet bar"
	if kind == fleetYield {
		msg = "spots: fleet bar yields, the bot would have no spot"
	}
	s.logger().Info(msg, "spot", maker, "via", kind, "char_level", s.w.Self.Level,
		"deaths", fv.Deaths, "bots", fv.Bots, "stays", fv.Stays, "kills", fv.Kills, "killer", fv.Killer, "probe", fv.Probe,
		"window", botclient.FleetWindow)
}

// fleetRunsAgain reports whether the pick that just ended leaves the bar to
// yield: it refused a spot, and the bot farms nothing and is on no trip.
func (s *Spots) fleetRunsAgain() bool {
	f := &s.visit.fleet
	return f.picking && !f.off && len(f.refused) > 0 && !s.visit.farming() && !(s.hooks.TripActive != nil && s.hooks.TripActive())
}

// pickSpot claims a spot as pick does. The fleet bar is on for the first run; when
// it refused a spot and the bot is left with none (fleetRunsAgain) it yields: the
// pick runs again with the bar off, as it has a spot today, and the line says so
// once a spot. Otherwise the spots it refused are named once a spot. Never a
// trip's bot nor a farming one: the bar costs those nothing.
func (s *Spots) pickSpot(now time.Time) {
	f := &s.visit.fleet
	f.picking, f.off, f.refused = true, false, f.refused[:0]
	defer func() { f.picking, f.off = false, false }()
	// One fight memo around both runs: the second does not work out the pack
	// fights again.
	defer s.closeFights(s.openFights(now))
	// Read once, before the first run: a run that claims nothing sets retryAt, which
	// would keep the leader of a demand party from its band in the runs after it.
	s.visit.toBand = s.bandRepicks(now)
	s.pickRouted(now)
	s.yieldFleet(now)
	// Inside this pick's fight memo and fleet state.
	s.pickPartyLower(now)
}

// yieldFleet is pickSpot's second run, with the fleet bar off, and its lines.
func (s *Spots) yieldFleet(now time.Time) {
	f := &s.visit.fleet
	if len(f.refused) == 0 {
		return
	}
	refused, yielded := slices.Clone(f.refused), false
	if s.fleetRunsAgain() {
		f.off = true
		s.pickRouted(now)
		yielded = s.visit.farming()
	}
	for _, x := range refused {
		switch {
		case yielded:
			s.logFleet(x.maker, fleetYield, x.v)
		case x.via == fleetPick:
			s.logFleet(x.maker, fleetPick, x.v)
		}
	}
}
