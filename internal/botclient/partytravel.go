package botclient

import (
	"time"
)

// A bot party's gatekeeper trip (docs/parties/spots.md, "Gatekeeper trip"):
// the leader plans it as a solo bot does, holds the destination's link at
// the gatekeeper for its bot members behind (the gather gate), lands, and
// holds at the landing until they come (regrouping). There is no party
// teleport on the server and bots of a bot party never whisper each other
// (D29): each member reads its leader's TeleportToLocation, which the
// server shows every player in sight of the jumper (restartpoint.go
// relocateLivePlayer), takes the same destination of the gatekeeper the
// leader stood at, and pays its own fee (gatekeeper.go Service.Teleport,
// pay). A member short of the fee, or refused, leaves the party; one that
// saw no such teleport answers it as today (members.md, "Events").

const (
	// partyTripGateRange is how far from a gatekeeper of the travel map the
	// leader may have stood, as the member saw it, when it jumped for that
	// jump to be that gatekeeper's teleport: the leader talks to it from
	// within the server's interaction distance.
	partyTripGateRange = 400
	// partyTripLandRange is how far from a destination of that gatekeeper
	// the leader may land: the server scatters a gatekeeper's landing by
	// gatekeeper.ScatterRadius (20) and moves it onto walkable ground.
	partyTripLandRange = 200
)

// partyTrip reports whether the bot is on its leader's gatekeeper trip as a
// member (travelTrip.follow): rules "leader" and "follow" leave it to rule
// "travel", and its supply trip does not answer the leader's teleport.
func (b *Brain) partyTrip() bool {
	return b.trip.follow && b.trip.v.active()
}

// partyTripEvent answers, ahead of the world's Apply, a join member's bot
// leader jumping by gatekeeper: the leader in sight within
// partyTripGateRange of a gatekeeper of the travel map, landing within
// partyTripLandRange of one of its destinations. A member carrying the fee
// (within its TravelPolicy.MaxPrice) and free of karma
// (KarmaPlayerCanUseGK) plans the same destination of the same gatekeeper;
// one that cannot leaves the party (leaveParty), as does one whose adena
// past the fee does not pay its way back from there to a spot of its level
// (wayBack, #915): a low-level member led far from any would be left broke
// there once the party ends. A carried member (it joined stranded, #946)
// is asked the fee only: it is stranded where it stands already, and its
// leader takes no trip while it knows of it (carrying). A member of a
// player's party (playerLed, #941) answers its leader's trip the same way,
// but never leaves over it: short of the fee or with karma it whispers its
// leader once and waits out the loss (cannotFollowTrip), and no way back
// is asked of it. A join member's gatekeeper trip of its own ends first
// (endJoinTrip); any other trip on keeps the member on it. Any other
// teleport of the leader is left to its loss (leaderEvent).
func (b *Brain) partyTripEvent(ev Event, now time.Time) {
	e, ok := ev.(TeleportToLocation)
	l, w := b.cfg.link, b.world
	if !ok || e.Fast || b.cfg.Travel == nil || !b.persona.Has(FeatureGatekeeperTrip) || e.ObjectID != w.Party.LeaderID {
		return
	}
	b.endJoinTrip(now)
	if b.trip.v.active() {
		return
	}
	bot := b.botJoinMember()
	if !bot && !b.playerLed() {
		return
	}
	if m := w.Party.Members[e.ObjectID]; m == nil || bot && m.Name != slotLeader(l.party) {
		return
	}
	o := w.Objects[e.ObjectID]
	if o == nil {
		return
	}
	gi, d, ok := b.cfg.Travel.TripTaken(o.Position(now), e.Pos)
	if !ok {
		return
	}
	var budget, adena int32
	if it, ok := w.Inventory.ByTemplate(adenaID); ok {
		adena = it.Count
		budget = min(b.persona.Travel.MaxPrice, adena)
	}
	if d.price > budget || w.Self.Karma > 0 {
		b.cannotFollowTrip("cannot follow its leader's gatekeeper trip", d.price)
		return
	}
	if back, ok := b.wayBack(d.at); bot && !b.partyStrand.carried && (!ok || int64(d.price)+back > int64(adena)) {
		b.leaveParty("its leader's gatekeeper trip leaves it no way back to a spot of its level", d.price)
		return
	}
	g := &b.cfg.Travel.gatekeepers[gi]
	tr := &b.trip
	tr.v = npcVisit{npcID: g.npcID, at: g.at}
	tr.step, tr.gk, tr.dest, tr.onward, tr.follow = tripTalk, gi, d, 0, true
}

// botJoinMember reports whether the bot is a join member of its bot party
// (CommandJoin, inBotParty), not its leader.
func (b *Brain) botJoinMember() bool {
	l := b.cfg.link
	return l != nil && l.party.Kind == CommandJoin && b.inBotParty() && !b.leading()
}

// endJoinTrip ends a gatekeeper trip of the bot's own (ownTrip) once it is
// a join member of its bot party (botJoinMember, #1024), in its leader's
// town as in another, as a player's party member's ends (endOwnVisits): one
// it planned before it joined (a member claims no spot). Rule "follow" runs
// above rule "travel", so left on it would never end, and would bar its
// leader's gatekeeper trip (partyTripEvent), the trip to its leader's town
// (tripToBotLeader) and its stranding (partyStrandTick, stranded). It runs
// ahead of the rules each turn (decide) and ahead of partyTripEvent's
// answer, so a leader jumping before the member's next turn is followed.
// No NPC is shunned for it.
func (b *Brain) endJoinTrip(now time.Time) {
	if b.botJoinMember() && b.ownTrip() {
		b.log.Info("party: a bot party member ends its own gatekeeper trip")
		b.trip.end(now, 0)
	}
}

// TripTaken finds the gatekeeper trip a jump from from to to took: the
// nearest gatekeeper within partyTripGateRange of from with a destination
// within partyTripLandRange of to, by index, and that destination.
func (m *TravelMap) TripTaken(from, to Point) (int, Destination, bool) {
	gate, land := int64(partyTripGateRange)*partyTripGateRange, int64(partyTripLandRange)*partyTripLandRange
	best, bestDist := -1, gate+1
	var dest Destination
	for gi := range m.gatekeepers {
		g := &m.gatekeepers[gi]
		dg := horizontal2(from, g.at)
		if dg >= bestDist {
			continue
		}
		for _, d := range g.dests {
			if horizontal2(to, d.at) <= land {
				best, bestDist, dest = gi, dg, d
				break
			}
		}
	}
	return best, dest, best >= 0
}

// cannotFollowTrip answers a member that cannot take its leader's
// gatekeeper trip: a member of its bot party leaves it (leaveParty); a
// member of a player's party stays (owner decision on #941), whispers its
// leader FeeWhisper once and waits out the loss (ruleLeader,
// leaderWatch.broke).
func (b *Brain) cannotFollowTrip(why string, fee int32) {
	if b.inBotParty() {
		b.leaveParty(why, fee)
		return
	}
	b.log.Info("party trip: cannot follow the player leader", "why", why, "fee", fee)
	b.lead.broke = true
}

// leaveParty takes a join member that cannot follow its leader's gatekeeper
// trip out of its bot party: it clears its slot (Status.PartyLeft "left",
// so the organizer drops it) and withdraws, and forgets its leader, so it
// neither whispers it nor casts /unstuck for it (D29); it plays solo.
func (b *Brain) leaveParty(why string, fee int32) {
	b.log.Info("party trip: leaving the party", "why", why, "fee", fee)
	b.clearSlot()
	b.lead = leaderWatch{}
}

// regrouping reports whether the leader, landed from a gatekeeper trip with
// bot members (travelTrip.regroupUntil), holds at the landing for them
// before it hunts: until every living bot member stands within GatherRange
// of it (memberAway), at most GatherWait from the landing.
func (b *Brain) regrouping(now time.Time) bool {
	tr := &b.trip
	if tr.regroupUntil.IsZero() {
		return false
	}
	if !now.Before(tr.regroupUntil) || !b.memberAway(now) {
		tr.regroupUntil = time.Time{}
		return false
	}
	return true
}

// memberAway reports whether a living bot member of the party the bot leads
// stands farther than GatherRange from it, where it is in sight, else where
// it was last reported (PartyMemberPosition), however far: a member still
// at the trip's start counts. One not reported yet counts too.
func (b *Brain) memberAway(now time.Time) bool {
	if !b.leadsBotParty() {
		return false
	}
	slot, from := b.cfg.link.party, b.world.Self.Position(now)
	r := int64(b.persona.Lead.WithDefaults().GatherRange)
	for id, m := range b.world.Party.Members {
		if !slotNames(slot, m.Name) || m.HP <= 0 {
			continue
		}
		pos := m.Pos
		if o := b.world.Objects[id]; o != nil {
			if o.Dead {
				continue
			}
			pos = o.Position(now)
		} else if m.PosAt.IsZero() {
			return true
		}
		if dist2(from, pos) > r*r {
			return true
		}
	}
	return false
}

// tripToBotLeader plans the gatekeeper trip of a join member of its bot
// party to the town nearest its leader (#995, docs/parties/members.md,
// "Joining from another town"): a healer the organizer seated with a leader
// of another town joins from where it stands. The leader's place is its
// party window's (mateAt); the trip is planned while the leader is out of
// sight and out of the member's walking reach (onFoot), so a member walking
// with its leader across the line between two towns' cells takes none, the
// town is out of that reach too, and its leader is not lost (a teleport the
// member answers under rule "leader"), the member not carried (its leader
// takes it, #946) nor on a supply or arena trip. A gatekeeper trip of its
// own (one it planned before it joined: a member claims no spot) ended on
// joining (endJoinTrip); within Travel.Gap of that end it waits. The trip is
// the leader's gatekeeper trip to the member's rules (travelTrip.follow):
// rules "leader" and "follow" leave it to rule "travel", which lands it
// there, and rule "follow" walks it to its leader from the landing. No path
// whose fares (within Travel.MaxPrice, planPath) its adena pays, a fare
// that leaves its way back from there to a spot of its level unpaid
// (wayBack, #915), karma, or the server's refusal (ruleTravel) takes it out
// of the party (leaveParty, slot cleared "left"). The trip's bypasses are
// rule "travel"'s, spaced as every gatekeeper trip's; it plans none within
// Travel.Gap of the last but the next teleport of its path.
func (b *Brain) tripToBotLeader(now time.Time) {
	l, tr := b.cfg.link, &b.trip
	if b.cfg.Travel == nil || l == nil || l.party.Kind != CommandJoin || !b.inBotParty() || b.leading() ||
		tr.follow || b.supplyTrip.active() || b.pvp.arena.active() || b.partyStrand.carried || !b.lead.lost.IsZero() {
		return
	}
	at, seen, ok := b.mateAt(b.world.Party.LeaderID, now)
	if !ok || seen {
		return
	}
	from := b.world.Self.Position(now)
	if b.onFoot(from, at) {
		return
	}
	t, near := b.nearestTown(at), b.nearestTown(from)
	if t == nil || near == nil || *t == *near || b.onFoot(from, *t) {
		return
	}
	here, ok := b.locate(from)
	if !ok {
		return
	}
	if tr.onward == 0 && !tr.endedAt.IsZero() && now.Sub(tr.endedAt) < b.persona.Travel.Gap {
		return
	}
	if !b.planPath(here, now, []Point{*t}, StoreTownRadius) {
		b.leaveParty("no gatekeeper trip its adena pays to its leader's town", 0)
		return
	}
	if back, ok := b.wayBack(*t); !ok || tr.price+back > b.adena() {
		fee := int32(tr.price)
		tr.end(now, 0)
		b.leaveParty("the trip to its leader's town leaves it no way back to a spot of its level", fee)
		return
	}
	tr.follow = true
	b.log.Info("party: taking a gatekeeper to the bot leader's town", "town", *t, "price", tr.price)
}
