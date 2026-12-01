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
}

// partyEndSettle is how long after its party ended headBackTick waits: the
// server resets the party windows on every leader change too
// (PartySmallWindowDeleteAll, then PartySmallWindowAll, party/party.go
// changeLeader), which may come in two reads.
const partyEndSettle = 2 * time.Second

// strandsAt reports whether the bot left at at would be stranded: the town
// nearest at, where its walk home ends and a death there restarts it, has
// no spot of the bot's level near it (farmsNear) and no way back to one
// (wayBack) the bot's adena pays. Without a travel map no place strands
// it. The answer at a town is memoized at the bot's level (strandCache),
// so an arbitrary at keys nothing.
func (b *Brain) strandsAt(at Point) bool {
	town := b.nearestTown(at)
	if town == nil {
		return false
	}
	back, ok := b.wayBack(*town)
	return !ok || back > b.adena()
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
// withdrawing, or by the same town as its leader (already there: leaving
// gains it nothing) is left alone.
//
// Pacing: one RequestWithdrawParty per party left, sent by ruleCommand
// under the frame bucket (the server gates it no further,
// network/partymatch.go withdrawParty).
func (b *Brain) partyStrandTick(now time.Time) {
	w := b.world
	p, s := &w.Party, &w.Self
	if !p.In() || p.LeaderID == s.ObjectID || s.Dead || b.orders.withdraw || b.trip.v.active() || b.cfg.Spots == nil {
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
// or the window of a leader change, disarms it.
func (b *Brain) partyEndEvent(member bool, now time.Time) {
	v := &b.partyStrand
	switch {
	case b.world.Party.In():
		v.home = false
	case member:
		v.home, v.endedAt = true, now
		b.wakeBy(now.Add(partyEndSettle))
	}
}

// headBackTick plans, once its party ended with it a member
// (partyStrand.home), the bot's way back to a spot of its level while it
// still carries the fare: where it stands has no spot of its level near it
// (spotNear), so it takes the trip its pick would (planTrip, else a
// pre-nuke mystic's starterTrip) at once, before an errand of the rules
// ahead of rule "spot" spends the fare. It waits partyEndSettle from the
// party's end, and while the bot is dead or
// fighting, holds a party slot (a bot party's join hold may take it back),
// or the trip gap since its last trip runs (TravelPolicy.Gap); in a party
// again, on a trip or at a spot, it has nothing to do. One plan per party
// end: with none its adena pays, the spot pick goes on as for any solo bot
// (claimFar, logNoSpot).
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
	if !ok || b.spotNear(here.at) {
		return
	}
	b.planTrip(here, now, false)
	if !tr.v.active() {
		b.starterTrip(here, now, 0)
	}
	if !tr.v.active() {
		b.log.Info("party ended far from a spot of its level: no way back its adena pays",
			"char_level", w.Self.Level, "adena", b.adena(), "trip_max", b.persona.Travel.MaxPrice)
		return
	}
	b.log.Info("party ended far from a spot of its level: heading back",
		"char_level", w.Self.Level, "adena", b.adena(), "trip_max", b.persona.Travel.MaxPrice)
}
