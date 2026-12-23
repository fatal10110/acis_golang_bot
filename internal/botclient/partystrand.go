package botclient

import "time"

// Party stranding (#933, after #915): a member led on foot far from any
// spot of its level, or killed there and restarted in that region's town,
// is a broke low-level solo bot there once its party ends. #915 kept the
// way back on the leader's gatekeeper trip (partyTripEvent); these keep it
// on foot and at the party's end:
//
//   - a member below its leader's level leaves the party once its leader
//     stands where the nearest town has no spot of the member's level and
//     its adena does not pay the fare back from there (partyStrandTick),
//     and does not join that leader again for partyStrandHold;
//   - a member whose party ended plans its way back at once, while it still
//     carries the fare, ahead of any errand that spends it (headBackTick).
//
// A party room names no spot, only the region its leader opened it in,
// and the bot lists only the rooms of its own region (roomsNearMe): where
// a party hunts is known only once its leader moves there.
//
// A bot already stranded (#946: stranded, no spot of its level in walking
// reach, no trip its adena pays, no safe far walk) gets out through a
// party: it volunteers for the rooms whatever its role, listing at once
// (mayVolunteer, ruleRooms), the organizer gives it first to a party whose
// leader is above it (botparty, composition.md), and a bot that joined its
// party stranded is carried (partyStrand.carried): partyStrandTick never
// takes it out, its leader's gatekeeper trip asks no way back of it, and a
// bot of its party hands it the fee it cannot pay before the party jumps
// (partyfare.go, #970), else the party walks it out on a route safe for
// it (claimFar) rather than leave it behind.

// partyStrandHold is how long the bot does not join again a leader whose
// party it left as stranding it (partyStrand.left): it picks no room of
// that leader and declines its room and party invitations. It is
// RoomPolicy's default Retry.
const partyStrandHold = 15 * time.Minute

// partyStrand is the bot's stranding state as a party member. The brain
// loop owns it.
type partyStrand struct {
	// left holds each leader, by name, whose party the bot left as
	// stranding it, until it may join that leader again; nil until the
	// first.
	left holds[string]
	// home is set when the bot's party ended with the bot a member, at
	// endedAt, until headBackTick planned its way back or found it needs
	// none.
	home    bool
	endedAt time.Time
	// carried is set while the bot is in a party it joined stranded
	// (stranded, #946), mirrored in PartyClaims for its bot leader
	// (carrying). It outlives the party's end by partyEndSettle, from
	// carryEnd: a leader change resets the party windows too, and the
	// party that comes back on it is the same party (partyEndEvent,
	// carryTick).
	carried  bool
	carryEnd time.Time
}

// partyEndSettle is how long after its party ended headBackTick waits: the
// server resets the party windows on every leader change too
// (PartySmallWindowDeleteAll, then PartySmallWindowAll, party/party.go
// changeLeader), which may come in two reads.
const partyEndSettle = 2 * time.Second

// strandsAt reports whether the bot left at at would be stranded: where its
// walk home ends, the town nearest at, and where a death there restarts it,
// the town of its restart point (escapeTown, #1225), each has a spot of the
// bot's level near it (farmsNear) or a way back to one (wayBack) the bot's
// adena pays; either with none strands it. Without a travel map no place
// strands it. The answer at a town is memoized at the bot's level
// (strandCache), so an arbitrary at keys nothing.
func (b *Brain) strandsAt(at Point) bool {
	walk, restart := b.nearestTown(at), b.escapeTown(at)
	if walk == nil {
		return false
	}
	for _, town := range []*Point{walk, restart} {
		if town == nil {
			continue
		}
		if back, ok := b.wayBack(*town); !ok || back > b.adena() {
			return true
		}
	}
	return false
}

// adena is the adena the bot carries.
func (b *Brain) adena() int64 {
	if it, ok := b.world.Inventory.ByTemplate(adenaID); ok {
		return int64(it.Count)
	}
	return 0
}

// partyStrandTick takes the bot out of the party it is a living member of
// at now when its leader, above the bot's level (the bot is below the
// party's band) and no GM the bot knows (a GM keeps every bot, as on a
// handover), stands, in sight or where the party window last reported it,
// where the bot would be stranded (strandsAt). A bot party member clears
// its slot as a leave does (Status.PartyLeft "left", so the organizer
// drops it) and forgets its leader, as one that cannot follow its leader's
// gatekeeper trip (leaveParty); any other withdraws (orders.withdraw). The
// leader is held partyStrandHold. A member on a trip (its leader's
// gatekeeper trip, whose landing partyTripEvent checked), already
// withdrawing, by the same town as its leader (already there: leaving
// gains it nothing), or carried (it joined stranded, #946: the party is
// its way out) is left alone.
//
// Pacing: one RequestWithdrawParty per party left, sent by ruleCommand
// under the frame bucket (the server gates it no further,
// network/partymatch.go withdrawParty).
func (b *Brain) partyStrandTick(now time.Time) {
	w := b.world
	p, s := &w.Party, &w.Self
	if !p.In() || p.LeaderID == s.ObjectID || s.Dead || b.orders.withdraw || b.trip.v.active() || b.cfg.Spots == nil ||
		b.partyStrand.carried {
		return
	}
	m := p.Members[p.LeaderID]
	if m == nil || m.Name == "" || s.Level >= m.Level || b.knownGM(m.Name, now) {
		return
	}
	lead, ok := b.leader(p.LeaderID, now)
	if !ok {
		return
	}
	// A member by the same town as its leader is already where the party
	// takes it: leaving strands it no less, and would only churn through
	// the local rooms; a party may yet carry it out.
	if town, here := b.nearestTown(lead.pos), b.nearestTown(s.Position(now)); town != nil && here != nil && *town == *here {
		return
	}
	if !b.strandsAt(lead.pos) {
		return
	}
	b.log.Info("party: leaving, its leader leads it where it has no way back to a spot of its level",
		"leader", m.Name, "char_level", s.Level, "leader_level", m.Level, "adena", b.adena())
	v := &b.partyStrand
	if v.left == nil {
		v.left = make(holds[string])
	}
	v.left.prune(now)
	v.left.set(m.Name, now.Add(partyStrandHold))
	if b.inBotParty() {
		b.clearSlot()
		b.lead = leaderWatch{}
		return
	}
	b.orders.withdraw = true
}

// strandLeft reports whether the bot left the party of leader as stranding
// it and may not join that leader again at now.
func (b *Brain) strandLeft(leader string, now time.Time) bool {
	return b.partyStrand.left.held(leader, now)
}

// partyEndEvent arms headBackTick at now when the event just applied ended
// the party the bot was a member of (member, before it): its leader
// dispersed it, the bot withdrew or was dismissed. A party joined again,
// or the window of a leader change, disarms it. A party joined (in no
// party before the event, wasIn) carries the bot when it joined stranded
// (partyStrand.carried, #946), or when it was carried in the party that
// ended within partyEndSettle before: that is a leader change
// (PartySmallWindowDeleteAll, then PartySmallWindowAll), and the bot may
// by then follow its leader's jump or hold a spot, which stranded does
// not count. Past partyEndSettle out of a party, carryTick ends the carry.
func (b *Brain) partyEndEvent(wasIn, member bool, now time.Time) {
	v := &b.partyStrand
	switch {
	case b.world.Party.In():
		v.home = false
		if !wasIn {
			kept := v.carried && !v.carryEnd.IsZero() && now.Sub(v.carryEnd) < partyEndSettle
			v.carryEnd = time.Time{}
			// A leader is never carried: a stranded bot that formed its own
			// party leads it out, and hands the fares (#970).
			b.setCarried(!b.leading() && (kept || b.stranded()))
		}
		return
	case wasIn && v.carried:
		v.carryEnd = now
		b.wakeBy(now.Add(partyEndSettle))
	}
	if member {
		v.home, v.endedAt = true, now
		b.wakeBy(now.Add(partyEndSettle))
	}
}

// carryTick ends the carry of a bot whose party ended partyEndSettle ago
// and did not come back (partyEndEvent): the party ended, not its leader
// changed.
func (b *Brain) carryTick(now time.Time) {
	v := &b.partyStrand
	if !v.carried || v.carryEnd.IsZero() || b.world.Party.In() || now.Sub(v.carryEnd) < partyEndSettle {
		return
	}
	v.carryEnd = time.Time{}
	b.setCarried(false)
}

// stranded reports whether the bot is stranded where it stands (#946):
// holding no spot and on no trip, its latest pick found none of its level
// in walking reach and no trip its adena pays (noSpotNone, noSpotRoute
// when every far walk was unsafe), or none on the map that fits it
// (noSpotUnfit). The earning mode's give-up is no stranding: it holds in
// town on its own pause.
func (b *Brain) stranded() bool {
	if b.cfg.Spots == nil || b.spot.farming() || b.trip.v.active() || b.spot.earn.stuck {
		return false
	}
	switch b.spot.why {
	case noSpotNone, noSpotRoute, noSpotUnfit:
		return true
	}
	return false
}

// setCarried sets partyStrand.carried and its PartyClaims mirror under the
// bot's name, which its bot leader reads (carrying).
func (b *Brain) setCarried(on bool) {
	b.partyStrand.carried = on
	if c, name := b.cfg.PartyClaims, b.world.Self.Name; c != nil && name != "" {
		c.Carry(name, on, b.adena())
	}
}

// carrying reports whether the bot leads a party a member of which joined
// it stranded (PartyClaims.carried, #946): such a member is broke, so the
// leader's gatekeeper trip waits for the bots of its party to hand it the
// fare (fareHold, #970), and a party none of whose bots can spare it takes
// the far walk instead (claimSpot, claimFar).
func (b *Brain) carrying() bool {
	c, p := b.cfg.PartyClaims, &b.world.Party
	if c == nil || !p.In() || p.LeaderID != b.world.Self.ObjectID {
		return false
	}
	names := make([]string, 0, len(p.Members))
	for _, m := range p.Members {
		names = append(names, m.Name)
	}
	return c.Carries(names)
}

// headBackTick plans, once its party ended with it a member
// (partyStrand.home), the bot's way back to a spot that fits it while it
// still carries the fare: where it stands has no spot near it that the pick
// would claim of its level (fitsNear: a spot of its level that fits by the
// model, or a starter spot), so it takes the trip its pick would (planTrip,
// else a pre-nuke mystic's starterTrip, else lowerTrip, #1425) at once, before
// an errand of the rules ahead of rule "spot" spends the fare. A bot in Rune
// whose spots of its level all fail the model is such a bot: spotNear, which
// looks at the level alone, finds a spot there. A lower spot that fits, in
// walking reach with room, is no trip's goal: the pick claims it
// (claimLower), and lowerTrip plans none. It waits partyEndSettle from the party's
// end, and while the bot is dead or
// fighting, holds a party slot (a bot party's join hold may take it back),
// or the trip gap since its last trip runs (TravelPolicy.Gap); in a party
// again, on a trip or at a spot, it has nothing to do. One plan per party
// end: with none its adena pays, or no spot on the map fitting it, the spot
// pick goes on as for any solo bot (claimFar, logNoSpot).
func (b *Brain) headBackTick(now time.Time) {
	v, w, tr := &b.partyStrand, b.world, &b.trip
	if !v.home {
		return
	}
	if w.Party.In() || tr.v.active() || b.spot.farming() || b.cfg.Spots == nil || b.cfg.Travel == nil {
		v.home = false
		return
	}
	l := b.cfg.link
	if now.Sub(v.endedAt) < partyEndSettle || w.Self.Dead || w.Self.InCombat || l != nil && l.party.Kind != 0 ||
		!tr.endedAt.IsZero() && now.Sub(tr.endedAt) < b.persona.Travel.Gap {
		return
	}
	v.home = false
	here, ok := b.locate(b.standing(now))
	if ok {
		here, ok = b.ashore(here)
	}
	if !ok || b.fitsNear(here.at, now) {
		return
	}
	b.planTrip(here, now, false)
	if !tr.v.active() {
		b.starterTrip(here, now, 0)
	}
	if !tr.v.active() {
		b.lowerTrip(here, now, 0)
	}
	if !tr.v.active() {
		// The fare is named only where it is what refuses: no spot fits the
		// bot by the model, or a lower one in reach is left to the pick.
		reason := "party ended far from a spot that fits it: no way back its adena pays"
		switch {
		case !b.fitsAnywhere(now):
			reason = "party ended far from a spot that fits it: none on the map fits it by the model"
		case b.claimableLower(here, now):
			reason = "party ended far from a spot of its level: a lower spot that fits is in reach, the pick claims it"
		}
		b.log.Info(reason,
			"char_level", w.Self.Level, "adena", b.adena(), "trip_max", b.persona.Travel.MaxPrice)
		return
	}
	b.log.Info("party ended far from a spot that fits it: heading back",
		"char_level", w.Self.Level, "adena", b.adena(), "trip_max", b.persona.Travel.MaxPrice)
}

// fitsNear reports whether a spot of the bot's level that fits it by the model
// (spotFits), or for a pre-nuke mystic a starter spot (starterFits), lies
// within max(MaxTravel, Wander) of at in straight line: spotNear asks the level
// alone, so a bot standing among spots of its level it fails (Rune, #1425) is
// not taken for one with a place to farm. A spot under its level window does
// not count: the bot heads for one of its level first (headBackTick). Not
// memoized: it runs once a party end.
func (b *Brain) fitsNear(at Point, now time.Time) bool {
	defer b.spot.closeFights(b.spot.openFights(now))
	r, p := b.cfg.Spots, &b.persona.Spots
	far := int64(max(p.MaxTravel, p.Wander))
	starter := b.starterMode()
	for i := range r.spots {
		sp := &r.spots[i]
		if horizontal2(at, Point{X: sp.Center.X, Y: sp.Center.Y}) <= far*far && (b.spotFits(sp, now) || starter && b.starterFits(sp, now)) {
			return true
		}
	}
	return false
}

// fitsAnywhere reports whether any spot of the map fits the bot at now as
// fitsNear counts: when none does, no trip finds one, and it is the model, not
// the fare, that leaves the bot where it stands.
func (b *Brain) fitsAnywhere(now time.Time) bool {
	defer b.spot.closeFights(b.spot.openFights(now))
	starter := b.starterMode()
	for i := range b.cfg.Spots.spots {
		sp := &b.cfg.Spots.spots[i]
		if starter && b.starterFits(sp, now) || b.spotFits(sp, now) || b.lowerFits(sp, now) {
			return true
		}
	}
	return false
}
