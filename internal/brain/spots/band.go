package spots

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// What fits the bot and its party's band, and the facts of the party's
// slot the claim reads: the port of spotFits, spotFitsBand, lowerFits and
// learnPack (spots.go), fitBand, misfit, farmsBand and leadsWide
// (partyspot.go), bandPackFits (party_member_fit.go) and the hunt's own
// holds (demandparty.go). Each reads the world, the persona, the registry
// and the slot of the party through view, so none is a hook.

// slot is the party slot of the brain's configuration.
func (s *Spots) slot() botclient.Command {
	if s.slotOf != nil {
		return s.slotOf()
	}
	return view.Slot(s.cfg)
}

// spotWeight is how many places of a spot the bot takes (view.SpotWeight).
func (s *Spots) spotWeight() int { return view.SpotWeight(s.w, s.slot()) }

// botLevels are the levels of the bot and the bot members it leads.
func (s *Spots) botLevels() (lo, hi int, ok bool) { return view.BotLevels(s.w, s.slot()) }

// leadsBotMembers reports whether the bot leads its party with a bot member.
func (s *Spots) leadsBotMembers() bool { return view.LeadsBotMembers(s.w, s.slot()) }

// partyHunt is the hunt of the demand party the bot leads.
func (s *Spots) partyHunt() *botclient.PartyHunt { return view.PartyHunt(s.w, s.slot()) }

// Fits reports whether sp fits the bot at now: its level, no pack a death
// taught it to pass over, no pack too much for its stats (PackFits) and
// nothing its repeated deaths bar (Hooks.DeathBars). False for a feature that
// is off.
func (s *Spots) Fits(sp *datapack.Spot, now time.Time) bool {
	if !s.active() || sp == nil {
		return false
	}
	return s.spotFits(sp, now)
}

func (s *Spots) spotFits(sp *datapack.Spot, now time.Time) bool {
	level := int(s.w.Self.Level)
	return s.spotFitsBand(sp, level, level, now)
}

// FitsBand is Fits for the levels lo to hi of a leader's bot members
// (FitBand): the pack bounds stay the bot's own, and a wide band's lowest
// members must last against the pack too. False for a feature that is off.
func (s *Spots) FitsBand(sp *datapack.Spot, lo, hi int, now time.Time) bool {
	if !s.active() || sp == nil {
		return false
	}
	return s.spotFitsBand(sp, lo, hi, now)
}

func (s *Spots) spotFitsBand(sp *datapack.Spot, lo, hi int, now time.Time) bool {
	self := &s.w.Self
	return s.spotOpen(sp, now) && s.p.Spots.FitsBand(sp, lo, hi) && !s.visit.pack.covers(sp, int(self.Level), self.RunSpeed, now) &&
		s.bandPackFits(sp, lo, hi, now) && !s.deathBars(sp, now)
}

// LowerFits reports whether sp fits the bot at now as a fallback under its level
// window (claimLower; a lower trip's goal, #1425). False for a feature that is
// off.
func (s *Spots) LowerFits(sp *datapack.Spot, now time.Time) bool {
	return s.active() && sp != nil && s.lowerFits(sp, now)
}

// lowerFits reports whether sp fits the bot at now as a fallback (claimLower):
// its monsters all under its level window (SpotPolicy.Above), no pack a death
// taught it to pass over, no pack too much for its stats (packFits) and
// nothing its repeated deaths bar. packFits stays the gate: the fallback only
// widens the level window downward.
func (s *Spots) lowerFits(sp *datapack.Spot, now time.Time) bool {
	self := &s.w.Self
	level := int(self.Level)
	return s.spotOpen(sp, now) && sp.MaxLevel < level-s.p.Spots.Above && !s.visit.pack.covers(sp, level, self.RunSpeed, now) &&
		s.packFits(sp, now) && !s.deathBars(sp, now)
}

// bandPackFits is packFits for a leader's bot members of levels lo to hi: the
// pack must be one the bot lasts against and, for a wide band, one its
// lowest-lived member does too (Hooks.MemberDie, kept by the running pick's
// memo, #1013). With no margin, nothing to judge by, or no such member, only
// the leader's own fit bounds the spot.
func (s *Spots) bandPackFits(sp *datapack.Spot, lo, hi int, now time.Time) bool {
	return s.packLasts(sp, lo, s.p.Spots.WideBand(lo, hi), now)
}

// packLasts is bandPackFits with lowest saying whether the member of level lo is
// asked too.
func (s *Spots) packLasts(sp *datapack.Spot, lo int, lowest bool, now time.Time) bool {
	margin, kill, die, ok := s.packOdds(sp, now)
	if !ok {
		return true
	}
	if die < margin*kill {
		return false
	}
	if !lowest {
		return true
	}
	mdie, ok := s.LowestDie(sp, lo, now, func() (float64, bool) {
		if s.hooks.MemberDie == nil {
			return 0, false
		}
		return s.hooks.MemberDie(sp, lo)
	})
	return !ok || mdie >= margin*kill
}

// learnPack widens the bound to the packs like sp on a death holding it at
// now, for DeathAvoid; a bound still running keeps covering what it did.
func (s *Spots) learnPack(sp *datapack.Spot, now time.Time) {
	p, self, k := &s.p.Spots, &s.w.Self, &s.visit.pack
	n := spotPack(sp)
	if p.PackShare <= 0 || p.DeathAvoid <= 0 || n <= 1 {
		return
	}
	next := packBound{pack: n * p.PackShare, above: sp.AggroLevel - int(self.Level), fast: sp.RunSpeed >= float64(self.RunSpeed), until: now.Add(p.DeathAvoid)}
	if now.Before(k.until) {
		next.pack, next.above, next.fast = min(next.pack, k.pack), min(next.above, k.above), next.fast && k.fast
	}
	*k = next
}

// FitBand is the levels a spot must fit (SpotPolicy.FitsBand): those of the
// bot members the bot leads while a spot of the map fits them, by level only;
// else the bot's own. band reports the members'. Band spots only beyond reach
// leave the candidates empty: the claim then takes a trip to one, else falls
// back to the bot's own level (claimOwn, #849). A band wider than any spot
// keeps its top member near (SpotPolicy.WideBand) fits every spot safe for its
// lowest member (#1007). The bot's own level for a feature that is off.
func (s *Spots) FitBand() (lo, hi int, band bool) {
	if !s.active() {
		return 0, 0, false
	}
	return s.fitBand()
}

func (s *Spots) fitBand() (lo, hi int, band bool) {
	own := int(s.w.Self.Level)
	lo, hi, ok := s.botLevels()
	if !ok {
		return own, own, false
	}
	r, p := s.registry(), &s.p.Spots
	if r == nil {
		return own, own, false
	}
	spots := r.Spots()
	for i := range spots {
		// A Seven Signs dungeon spot opens to no band: only to a member
		// (spotOpen).
		if spots[i].Event == "" && p.FitsBand(&spots[i], lo, hi) {
			return lo, hi, true
		}
	}
	return own, own, false
}

// misfit reports whether the spot the bot holds fails its members' band while
// a spot of the map fits it: the leader looks for one that does, as an
// outlevelled bot does, every spotRetry, and keeps it while it fits its own
// level and none of the band is in reach (claimOwn). A spot farmed beside is no
// claim to keep.
func (s *Spots) misfit() bool {
	v := &s.visit
	if !v.held {
		return false
	}
	lo, hi, band := s.fitBand()
	return band && !s.p.Spots.FitsBand(s.spotAt(v.idx), lo, hi)
}

// farmsBand reports whether the bot holds or farms beside a spot that fits the
// levels it seeks (fitBand): a leader there takes no trip to a full spot.
func (s *Spots) farmsBand() bool {
	v := &s.visit
	if !v.farming() {
		return false
	}
	lo, hi, _ := s.fitBand()
	return s.p.Spots.FitsBand(s.spotAt(v.idx), lo, hi)
}

// leadsWide reports whether the bot leads bot members whose band is wide
// (SpotPolicy.WideBand) while a spot of the map fits it (fitBand): its spots
// rank by the party's exp an hour first (claimOrder) and it outlevels none of
// them (outleveled).
func (s *Spots) leadsWide() bool {
	lo, hi, band := s.fitBand()
	return band && s.p.Spots.WideBand(lo, hi)
}

// huntHolds reports whether the spot the bot holds is its party's hunt spot:
// the spotRetry re-pick passes over it although it outlevels it or its
// members' band misfits it (repicks), while the hunt stands.
func (s *Spots) huntHolds() bool {
	h, v := s.partyHunt(), &s.visit
	return h != nil && v.held && s.spotAt(v.idx).Maker == h.Spot
}

// demandHolds reports whether a live want claim holds the spot (Hooks.DemandHolds).
func (s *Spots) demandHolds() bool { return s.hooks.DemandHolds != nil && s.hooks.DemandHolds() }

// overClaimed reports whether the spot the bot holds takes too many claims to
// keep: past its cap, or, for its party's hunt spot, which the party claims
// past the cap, past its limit.
func (s *Spots) overClaimed() bool {
	r, i := s.registry(), s.visit.idx
	if s.huntHolds() {
		return !r.WithinLimit(i, 0)
	}
	return r.OverCap(i)
}

// outleveled reports whether the bot's level is past its spot's highest
// monster by more than Persona.Spots.Outlevel: a solo bot's rule, and a
// leader's at a spot its members' band does not fit. A leader of a wide band
// at a spot of it outlevels none (#1007).
func (s *Spots) outleveled() bool {
	v := &s.visit
	if !v.held || int(s.w.Self.Level) <= s.spotAt(v.idx).MaxLevel+s.p.Spots.Outlevel {
		return false
	}
	// A leader of a wide band holds a spot safe for its lowest member, under
	// its own level by design (#1007): misfit judges it.
	return !s.leadsWide() || !s.farmsBand()
}

// overRisk reports whether the pack of the spot the bot holds no longer fits
// its stats (packFits), as when it took the spot before its stats came in or
// its potions ran out: it looks for one that fits, of its level, else a trip,
// else the highest under its level window (claimLower), else a trip to one
// (lowerTrip), and keeps the one it holds with none.
func (s *Spots) overRisk(now time.Time) bool {
	v := &s.visit
	return v.held && !s.packFits(s.spotAt(v.idx), now)
}

// repicks reports whether the rule picks a spot again at now: past retryAt,
// with none held, an earning spot, a pack over its stats (overRisk) or the
// spot past its cap (overClaimed), or a fallback under its level window, a
// spot it outlevelled or its party's band misfits. A lower spot a live want
// claim holds (demandHolds, DH1) and a demand party's hunt spot (huntHolds,
// DH5) are kept past those last three; overRisk and overClaimed still move
// either, which gives the claim back; a hunt spot is past its claims only past
// its limit. A demand party's leader off its hunt spot also picks again every
// spotRetry (Hooks.HuntMoves).
func (s *Spots) repicks(now time.Time) bool {
	return s.bandRepicks(now) || s.huntMoves(now)
}

// bandRepicks is repicks but for a demand party's hunt spot.
func (s *Spots) bandRepicks(now time.Time) bool {
	v := &s.visit
	return !now.Before(v.retryAt) && (!v.held || v.earning || s.overRisk(now) || s.overClaimed() ||
		(v.lower || s.outleveled() || s.misfit()) && !s.demandHolds() && !s.huntHolds())
}

func (s *Spots) huntMoves(now time.Time) bool {
	return s.hooks.HuntMoves != nil && s.hooks.HuntMoves(now)
}
