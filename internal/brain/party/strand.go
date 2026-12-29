package party

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Party stranding (#933, after #915; #946, #1225): a member led on foot far from any
// spot of its level, or killed there and restarted in that region's town, is a
// broke low-level solo bot there once its party ends. The leader's gatekeeper trip
// keeps the way back (travel.go); these keep it on foot and at the party's end:
//
//   - a member below its leader's level leaves the party once its leader stands where
//     the bot would be stranded and its adena does not pay the fare back from there
//     (StrandTick), and does not join that leader again for botclient.PartyStrandHold;
//   - a member whose party ended plans its way back at once, while it still carries
//     the fare, ahead of any errand that spends it (HeadBackTick);
//   - a bot already stranded where it stands that joined its party so (Carried) is
//     carried: StrandTick never takes it out, its leader's trip asks no way back of it
//     and, under a bot leader, the leader's fare call is the fares'.
//
// This file is the port of partystrand.go. It sends no frame itself: the withdrawal
// is orders' (RequestWithdrawParty, one per party left, under the frame bucket; the
// server gates it no further, network/partymatch.go withdrawParty) and the head
// back only plans a trip, whose gatekeeper bypasses are the trip rule's and spaced
// as every trip's.

// strand is the bot's stranding state as a party member. The brain's goroutine owns
// it.
type strand struct {
	// left holds each leader, by name, whose party the bot left as stranding it,
	// until it may join that leader again.
	left kit.Holds[string]
	// home is set when the bot's party ended with the bot a member, at endedAt, until
	// HeadBackTick planned its way back or found it needs none.
	home    bool
	endedAt time.Time
	// carried is set while the bot is in a party it joined stranded, mirrored in
	// PartyClaims for its bot leader (view.Carrying). It outlives the party's end by
	// botclient.PartyEndSettle, from carryEnd: a leader change resets the party
	// windows too, and the party that comes back on it is the same party (PartyEnd,
	// CarryTick).
	carried  bool
	carryEnd time.Time
}

// strandsAt reports whether the bot left at at would be stranded: where its walk
// home ends, the town nearest at, and where a death there restarts it, the town of
// its restart point (Trip.EscapeTown, #1225), each has a spot of the bot's level
// near it or a way back to one (Trip.WayBack) the bot's adena pays; either with
// none strands it. Without a travel map no place strands it, nor with no trip.
func (s *spotSide) strandsAt(at Point) bool {
	p := s.p
	walk := p.nearestTown(at)
	if walk == nil {
		return false
	}
	restart := p.trip.EscapeTown(at)
	if restart == nil {
		restart = walk
	}
	adena := view.Adena(p.w)
	for _, town := range []*Point{walk, restart} {
		if back, ok := p.trip.WayBack(*town); !ok || back > adena {
			return true
		}
	}
	return false
}

// StrandTick takes the bot out of the party it is a living member of at now when
// its leader, above the bot's level (the bot is below the party's band) and no GM
// the bot knows (a GM keeps every bot, as on a handover), stands, in sight or where
// the party window last reported it, where the bot would be stranded (strandsAt). A
// bot party member clears its slot as a leave does (Status.PartyLeft "left", so the
// organizer drops it) and forgets its leader, as one that cannot follow its
// leader's gatekeeper trip (leaveParty); any other withdraws (Orders.Withdraw). The
// leader is held botclient.PartyStrandHold. A member on a trip (its leader's
// gatekeeper trip, whose landing PartyTripEvent checked), already withdrawing, by
// the same town as its leader (already there: leaving gains it nothing), or carried
// (it joined stranded: the party is its way out) is left alone. It is the kernel's
// call "partyStrandTick". Off: nothing.
//
// Pacing: one RequestWithdrawParty per party left, sent by orders' rule "command"
// under the frame bucket.
func (p *Party) StrandTick(now time.Time) {
	if !p.active() {
		return
	}
	w, s := p.w, &p.side
	pt, self := &w.Party, &w.Self
	if !pt.In() || pt.LeaderID == self.ObjectID || self.Dead || p.orders.Withdrawing() || p.trip.Active() || p.cfg.Spots == nil ||
		s.strand.carried {
		return
	}
	m := pt.Members[pt.LeaderID]
	if m == nil || m.Name == "" || self.Level >= m.Level || s.knownGM(m.Name, now) {
		return
	}
	lead, _, ok := p.mateAt(pt.LeaderID, now)
	if !ok {
		return
	}
	// A member by the same town as its leader is already where the party takes it:
	// leaving strands it no less, and would only churn through the local rooms; a
	// party may yet carry it out.
	if town, here := p.nearestTown(lead), p.nearestTown(self.Position(now)); town != nil && here != nil && *town == *here {
		return
	}
	if !s.strandsAt(lead) {
		return
	}
	p.info("party: leaving, its leader leads it where it has no way back to a spot of its level",
		"leader", m.Name, "char_level", self.Level, "leader_level", m.Level, "adena", view.Adena(w))
	v := &s.strand
	v.left.Prune(now)
	v.left.Set(m.Name, now.Add(botclient.PartyStrandHold))
	if view.InBotParty(w, p.slot()) {
		p.ClearSlot()
		p.death.ResetWatch()
		return
	}
	p.orders.Withdraw()
}

// StrandLeft reports whether the bot left the party of leader as stranding it and
// may not join that leader again at now (prompts' SetStrandLeft: the room pick and
// the invitations decline it). Off: false.
func (p *Party) StrandLeft(leader string, now time.Time) bool {
	return p != nil && p.side.strand.left.Held(leader, now)
}

// PartyEnd arms HeadBackTick at now when the event just applied ended the party the
// bot was a member of (member, before it): its leader dispersed it, the bot withdrew
// or was dismissed. A party joined again, or the window of a leader change, disarms
// it. A party joined (in no party before the event, wasIn) carries the bot when it
// joined stranded (#946), or when it was carried in the party that ended within
// botclient.PartyEndSettle before: that is a leader change (PartySmallWindowDeleteAll,
// then PartySmallWindowAll), and the bot may by then follow its leader's jump or hold
// a spot, which stranded does not count. Past the settle out of a party, CarryTick
// ends the carry. It is the kernel's handler "partyEnd", after Apply. Off: nothing.
func (p *Party) PartyEnd(wasIn, member bool, now time.Time) {
	if !p.active() {
		return
	}
	s := &p.side
	v := &s.strand
	switch {
	case p.w.Party.In():
		v.home = false
		if !wasIn {
			kept := v.carried && !v.carryEnd.IsZero() && now.Sub(v.carryEnd) < botclient.PartyEndSettle
			v.carryEnd = time.Time{}
			// A leader is never carried: a stranded bot that formed its own party leads
			// it out, and hands the fares.
			s.setCarried(!view.Leading(p.w) && (kept || s.stranded()))
		}
		return
	case wasIn && v.carried:
		v.carryEnd = now
		s.wakeBy(now.Add(botclient.PartyEndSettle))
	}
	if member {
		v.home, v.endedAt = true, now
		s.wakeBy(now.Add(botclient.PartyEndSettle))
	}
}

// StrandDue is the time the settle after a party ended wakes the brain at and
// whether it still does, StrandSpend disarms it once its time is not after now: the
// wake source of the stranding (the present wakeBy(now + partyEndSettle)).
func (p *Party) StrandDue() (time.Time, bool) {
	if p == nil {
		return time.Time{}, false
	}
	return p.side.wake.Due()
}

// StrandSpend is StrandDue's spend.
func (p *Party) StrandSpend(now time.Time) {
	if p != nil {
		p.side.wake.Spend(now)
	}
}

// wakeBy brings the next decision forward to t, never later.
func (s *spotSide) wakeBy(t time.Time) {
	if !s.wake.Armed || t.Before(s.wake.At) {
		s.wake.At, s.wake.Armed = t, true
	}
}

// CarryTick ends the carry of a bot whose party ended botclient.PartyEndSettle ago
// and did not come back (PartyEnd): the party ended, not its leader changed. It is
// the kernel's call "carryTick". Off: nothing.
func (p *Party) CarryTick(now time.Time) {
	if !p.active() {
		return
	}
	s := &p.side
	v := &s.strand
	if !v.carried || v.carryEnd.IsZero() || p.w.Party.In() || now.Sub(v.carryEnd) < botclient.PartyEndSettle {
		return
	}
	v.carryEnd = time.Time{}
	s.setCarried(false)
}

// Stranded reports a bot stranded where it stands (#946; status' Hooks.Stranded,
// which publishes it for a bot in no party): holding no spot and on no trip, its
// latest pick found none of its level in walking reach and no trip its adena pays,
// or none on the map that fits it (Spots.Stranding). The earning mode's give-up is
// no stranding: it holds in town on its own pause. Off: false.
func (p *Party) Stranded() bool { return p.active() && p.side.stranded() }

func (s *spotSide) stranded() bool {
	p := s.p
	if p.cfg.Spots == nil || p.trip.Active() || p.spots.Stuck() {
		return false
	}
	if f := p.spots.Farm(); f.Held || f.Beside {
		return false
	}
	return p.spots.Stranding()
}

// Carried reports a bot carried by the party it joined stranded (status' Hooks.Carried,
// published for a bot in a party). Off: false.
func (p *Party) Carried() bool { return p != nil && p.side.strand.carried }

// setCarried sets the carry and its PartyClaims mirror under the bot's name, which
// its bot leader reads (view.Carrying).
func (s *spotSide) setCarried(on bool) {
	p := s.p
	s.strand.carried = on
	if c, name := p.cfg.PartyClaims, p.w.Self.Name; c != nil && name != "" {
		c.Carry(name, on, view.Adena(p.w))
	}
}

// knownGM reports whether name is a GM the bot knows at now: a commander or a GM a
// database check confirmed, in sight or a known sender.
func (s *spotSide) knownGM(name string, now time.Time) bool {
	a := s.p.cfg.Authority
	return a != nil && a.KnowsName(s.p.w, name, now)
}

// HeadBackTick plans, once its party ended with it a member (strand.home), the bot's
// way back to a spot that fits it while it still carries the fare: where it stands has
// no spot near it that the pick would claim of its level (fitsNear: a spot of its
// level that fits by the model, or a starter spot), so it takes the trip its pick
// would (Trip.PlanTrip, else a pre-nuke mystic's StarterTrip, else LowerTrip, #1425) at
// once, before an errand of the rules ahead of rule "spot" spends the fare. A bot in
// Rune whose spots of its level all fail the model is such a bot: the level alone
// finds a spot there. A lower spot that fits, in walking reach with room, is no trip's
// goal: the pick claims it, and LowerTrip plans none. It waits botclient.PartyEndSettle
// from the party's end, and while the bot is dead or fighting, holds a party slot (a
// bot party's join hold may take it back), or the trip gap since its last trip runs
// (TravelPolicy.Gap); in a party again, on a trip or at a spot, it has nothing to do.
// One plan per party end: with none its adena pays, or no spot on the map fitting it,
// the spot pick goes on as for any solo bot. It is the kernel's call "headBackTick".
// Off: nothing.
func (p *Party) HeadBackTick(now time.Time) {
	if !p.active() {
		return
	}
	s := &p.side
	v, w := &s.strand, p.w
	if !v.home {
		return
	}
	farm := p.spots.Farm()
	if w.Party.In() || p.trip.Active() || farm.Held || farm.Beside || p.cfg.Spots == nil || p.cfg.Travel == nil {
		v.home = false
		return
	}
	if now.Sub(v.endedAt) < botclient.PartyEndSettle || w.Self.Dead || w.Self.InCombat || p.slot().Kind != 0 ||
		!p.trip.EndedAt().IsZero() && now.Sub(p.trip.EndedAt()) < p.p.Travel.Gap {
		return
	}
	v.home = false
	walker := p.follow.d.Walker
	if walker == nil {
		return
	}
	here, ok := walker.Locate(walker.Standing(now))
	if ok {
		here, ok = p.spots.Ashore(here)
	}
	if !ok || s.fitsNear(here.At, now) {
		return
	}
	p.trip.PlanTrip(here, now, false)
	if !p.trip.Active() {
		p.trip.StarterTrip(here, now, 0)
	}
	if !p.trip.Active() {
		p.trip.LowerTrip(here, now, 0)
	}
	if !p.trip.Active() {
		// The fare is named only where it is what refuses: no spot fits the bot by the
		// model, or a lower one in reach is left to the pick.
		reason := "party ended far from a spot that fits it: no way back its adena pays"
		switch {
		case p.spots.CutOff(now):
			reason = "party ended far from a spot that fits it: cut off, no gatekeeper or spot reachable from where it stands"
		case !s.fitsAnywhere(now):
			reason = "party ended far from a spot that fits it: none on the map fits it by the model"
		case p.spots.ClaimableLower(here, now):
			reason = "party ended far from a spot of its level: a lower spot that fits is in reach, the pick claims it"
		}
		p.info(reason, "char_level", w.Self.Level, "adena", view.Adena(w), "trip_max", p.p.Travel.MaxPrice)
		return
	}
	p.info("party ended far from a spot that fits it: heading back",
		"char_level", w.Self.Level, "adena", view.Adena(w), "trip_max", p.p.Travel.MaxPrice)
}

// fitsNear reports whether a spot of the bot's level that fits it by the model
// (Spots.Fits), or for a pre-nuke mystic a starter spot (Spots.StarterFits), lies
// within max(MaxTravel, Wander) of at in straight line: the level alone would find a
// bot standing among spots of its level it fails (Rune, #1425) a place to farm. A
// spot under its level window does not count: the bot heads for one of its level
// first (HeadBackTick). Not memoized: it runs once a party end.
func (s *spotSide) fitsNear(at Point, now time.Time) bool {
	p := s.p
	opened := p.spots.OpenFights(now)
	defer p.spots.CloseFights(opened)
	pol := &p.p.Spots
	far := int64(max(pol.MaxTravel, pol.Wander))
	starter := p.spots.StarterMode()
	for i := range p.cfg.Spots.Len() {
		sp := p.spots.Spot(i)
		if sp != nil && sqDist(at, Point{X: sp.Center.X, Y: sp.Center.Y}) <= far*far && (p.spots.Fits(sp, now) || starter && p.spots.StarterFits(sp, now)) {
			return true
		}
	}
	return false
}

// fitsAnywhere reports whether any spot of the map fits the bot at now as fitsNear
// counts: when none does, no trip finds one, and it is the model, not the fare, that
// leaves the bot where it stands.
func (s *spotSide) fitsAnywhere(now time.Time) bool {
	p := s.p
	opened := p.spots.OpenFights(now)
	defer p.spots.CloseFights(opened)
	starter := p.spots.StarterMode()
	for i := range p.cfg.Spots.Len() {
		sp := p.spots.Spot(i)
		if sp != nil && (starter && p.spots.StarterFits(sp, now) || p.spots.Fits(sp, now) || p.spots.LowerFits(sp, now)) {
			return true
		}
	}
	return false
}
