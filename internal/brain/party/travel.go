package party

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// A bot party's gatekeeper trip (docs/parties/spots.md, "Gatekeeper trip"): the leader
// plans it as a solo bot does, holds the destination's link at the gatekeeper for its
// bot members behind (the gather gate, GatherHold), lands, and holds at the landing
// until they come (Regrouping). There is no party teleport on the server and bots of a
// bot party never whisper each other (D29): each member reads its leader's
// TeleportToLocation, which the server shows every player in sight of the jumper
// (restartpoint.go relocateLivePlayer), takes the same destination of the gatekeeper
// the leader stood at, and pays its own fee (gatekeeper.go Service.Teleport, pay). A
// member short of the fee, or refused, leaves the party; one that saw no such teleport
// answers it as today (members.md, "Events"). This file is the port of partytravel.go.
// Every packet of the trip is the trip's own (talk, list link, destination link) under
// its pacing; nothing here sends one.

// botJoinMember reports whether the bot is a join member of its bot party, not its
// leader.
func (p *Party) botJoinMember() bool {
	slot := p.slot()
	return slot.Kind == botclient.CommandJoin && view.InBotParty(p.w, slot) && !view.Leading(p.w)
}

// PartyTripEvent answers, ahead of the world's Apply, a join member's bot leader
// jumping by gatekeeper (the kernel's handler "partyTrip", in the slot of
// TeleportToLocation that runs before Apply): the leader in sight within
// reach of a gatekeeper of the travel map, landing within reach of one of its
// destinations (TravelMap.TripTaken). A member carrying the
// fee (within its TravelPolicy.MaxPrice) and free of karma (KarmaPlayerCanUseGK) plans
// the same destination of the same gatekeeper (Trip.BeginFollow); one that cannot
// leaves the party (CannotFollow), as does one whose adena past the fee does not pay its
// way back from there to a spot of its level (Trip.WayBack, #915): a low-level member
// led far from any would be left broke there once the party ends. A carried member (it
// joined stranded, #946) is asked the fee only: it is stranded where it stands already,
// and its leader takes no trip while it knows of it. A member of a player's party
// (#941) answers its leader's trip the same way, but never leaves over it: short of the
// fee or with karma it whispers its leader once and waits out the loss, and no way back
// is asked of it. A join member's gatekeeper trip of its own ends first (EndJoinTrip);
// any other trip on keeps the member on it. Any other teleport of the leader is left to
// its loss (death's leader watch). Off: nothing.
func (p *Party) PartyTripEvent(ev botclient.Event, now time.Time) {
	e, ok := ev.(botclient.TeleportToLocation)
	if !p.active() || !ok || e.Fast || p.cfg.Travel == nil || !p.p.Has(botclient.FeatureGatekeeperTrip) || e.ObjectID != p.w.Party.LeaderID {
		return
	}
	p.EndJoinTrip(now)
	if p.trip.Active() {
		return
	}
	bot := p.botJoinMember()
	if !bot && !p.playerLed() {
		return
	}
	if m := p.w.Party.Members[e.ObjectID]; m == nil || bot && m.Name != slotLeader(p.slot()) {
		return
	}
	o := p.w.Objects[e.ObjectID]
	if o == nil {
		return
	}
	gi, d, ok := p.cfg.Travel.TripTaken(o.Position(now), e.Pos)
	if !ok {
		return
	}
	adena := int32(view.Adena(p.w))
	budget := min(p.p.Travel.MaxPrice, adena)
	if d.Price() > budget || p.w.Self.Karma > 0 {
		p.CannotFollow("cannot follow its leader's gatekeeper trip", d.Price())
		return
	}
	if back, ok := p.trip.WayBack(d.At()); bot && !p.side.strand.carried && (!ok || int64(d.Price())+back > int64(adena)) {
		p.leaveParty("its leader's gatekeeper trip leaves it no way back to a spot of its level", d.Price())
		return
	}
	p.trip.BeginFollow(gi, d)
}

// EndJoinTrip ends a gatekeeper trip of the bot's own once it is a join member of its
// bot party, in its leader's town as in another, as a player's party member's ends: one
// it planned before it joined (a member claims no spot). Rule "follow" runs above rule
// "travel", so left on it would never end, and would bar its leader's gatekeeper trip
// (PartyTripEvent), the trip to its leader's town (TripToBotLeader) and its stranding
// (StrandTick, Stranded). It is the kernel's call "endJoinTrip", ahead of the rules
// each turn, and PartyTripEvent's first step, so a leader jumping before the member's
// next turn is followed. No NPC is shunned for it. Off: nothing.
func (p *Party) EndJoinTrip(now time.Time) {
	if p.active() && p.botJoinMember() && p.ownTrip() {
		p.info("party: a bot party member ends its own gatekeeper trip")
		p.trip.End(now, 0)
	}
}

// CannotFollow answers a member that cannot take its leader's gatekeeper trip (trip's
// Hooks.CannotFollow): a member of its bot party leaves it (leaveParty); a member of a
// player's party stays (owner decision on #941), whispers its leader FeeWhisper once and
// waits out the loss (death's leader watch, Broke). Off: nothing.
func (p *Party) CannotFollow(why string, fee int32) {
	if !p.active() {
		return
	}
	if view.InBotParty(p.w, p.slot()) {
		p.leaveParty(why, fee)
		return
	}
	p.info("party trip: cannot follow the player leader", "why", why, "fee", fee)
	p.death.MarkBroke()
}

// leaveParty takes a join member that cannot follow its leader's gatekeeper trip out of
// its bot party: it clears its slot (Status.PartyLeft "left", so the organizer drops it)
// and withdraws, and forgets its leader, so it neither whispers it nor casts /unstuck
// for it (D29); it plays solo. attrs are the line's own attributes.
func (p *Party) leaveParty(why string, fee int32, attrs ...any) {
	p.info("party trip: leaving the party", append([]any{"why", why, "fee", fee}, attrs...)...)
	p.ClearSlot()
	p.death.ResetWatch()
}

// Regrouping reports whether the leader, landed from a gatekeeper trip with bot members
// (Trip.RegroupUntil), holds at the landing for them before it hunts (trip's
// Hooks.Regrouping): until every living bot member stands within GatherRange of it
// (memberAway), at most GatherWait from the landing. Off: false.
func (p *Party) Regrouping(now time.Time) bool {
	if !p.active() {
		return false
	}
	until := p.trip.RegroupUntil()
	if until.IsZero() {
		return false
	}
	if !now.Before(until) || !p.side.memberAway(now) {
		p.trip.EndRegroup()
		return false
	}
	return true
}

// memberAway reports whether a living bot member of the party the bot leads stands
// farther than GatherRange from it, where it is in sight, else where it was last
// reported (PartyMemberPosition), however far: a member still at the trip's start counts.
// One not reported yet counts too.
func (s *spotSide) memberAway(now time.Time) bool {
	p := s.p
	slot := p.slot()
	if !view.LeadsBotParty(p.w, slot) {
		return false
	}
	from := p.w.Self.Position(now)
	r := int64(p.p.Lead.WithDefaults().GatherRange)
	for id, m := range p.w.Party.Members {
		if !slotNames(slot, m.Name) || m.HP <= 0 {
			continue
		}
		pos := m.Pos
		if o := p.w.Objects[id]; o != nil {
			if o.Dead {
				continue
			}
			pos = o.Position(now)
		} else if m.PosAt.IsZero() {
			return true
		}
		if sqDist(from, pos) > r*r {
			return true
		}
	}
	return false
}

// TripToBotLeader plans the gatekeeper trip of a join member of its bot party to the town
// nearest its leader (#995, docs/parties/members.md, "Joining from another town"): a
// healer the organizer seated with a leader of another town joins from where it stands.
// The leader's place is its party window's; the trip is planned while the leader is out of
// sight and out of the member's walking reach (mateOnFoot), so a member walking with its
// leader across the line between two towns' cells takes none, the town is out of that
// reach too, and its leader is not lost (a teleport the member answers under rule
// "leader"), the member not carried (its leader takes it, #946) nor on a supply or arena
// trip. A gatekeeper trip of its own (one it planned before it joined) ended on joining
// (EndJoinTrip); within Travel.Gap of that end it waits. With no teleport landing
// in the leader's town, the trip goes to one short of it, or the member walks on
// (townForLeader, #1720). The trip is the leader's
// gatekeeper trip to the member's rules (Trip.FollowTrip): rules "leader" and "follow"
// leave it to rule "travel", which lands it there, and rule "follow" walks it to its
// leader from the landing. With no path, a member farther from every gatekeeper than the
// trip search walks first recalls by Scroll of Escape to a town it gets there from
// (townRecall, rule "follow"; #1720). Else no path whose fares (within Travel.MaxPrice)
// its adena pays, a fare that leaves its way back from there to a spot of its level unpaid
// (Trip.WayBack, #915), karma, or the server's refusal (rule "travel") takes it out of
// the party (leaveParty, slot cleared "left", the reason logged, whyNoTrip). A trip
// under way (a trainer's hop outlives EndJoinTrip) is waited out. The trip's bypasses are
// rule "travel"'s, spaced as every gatekeeper trip's; it plans none within Travel.Gap of
// the last but the next teleport of its path. A dead member plans none and stays in the
// party, which may raise it. While its leader lies dead or is reported off the
// navigation it leaves no party (keepParty), and once a dead leader stood up it plans nothing until its place is
// reported anew: both restart in town seconds apart, and the report is the corpse's
// (#1720). It is the kernel's call "tripToBotLeader". Off: nothing.
func (p *Party) TripToBotLeader(now time.Time) {
	if !p.active() {
		return
	}
	// The call runs every decision: the walk a death's record names (MemberDeath).
	p.trackMember(now)
	if m := p.w.Party.Members[p.w.Party.LeaderID]; m != nil && m.HP <= 0 {
		p.follow.corpse.downAt = now
	}
	p.away.held = p.tripToBotLeader(now)
}

// tripToBotLeader is TripToBotLeader's decision at now: the return that ended it.
func (p *Party) tripToBotLeader(now time.Time) tripHold {
	s := &p.side
	// A recall goes on only while this decision finds the member still stranded.
	recall := p.follow.recall
	p.follow.recall = townRecall{}
	switch {
	case p.w.Self.Dead:
		return holdDead
	case p.cfg.Travel == nil:
		return holdNoMap
	case !p.botJoinMember():
		return holdUnseated
	case p.trip.Follow():
		return holdFollowing
	case p.trip.Active():
		return holdOwnTrip
	case p.follow.d.SupplyTrip.Active():
		return holdSupply
	case p.hooks.ArenaTrip != nil && p.hooks.ArenaTrip():
		return holdArena
	case s.strand.carried:
		return holdCarried
	case !p.death.Watch().Lost.IsZero():
		return holdLeaderLost
	}
	at, seen, ok := p.mateAt(p.w.Party.LeaderID, now)
	if !ok || seen {
		return holdNoReport
	}
	leader := p.w.Party.Members[p.w.Party.LeaderID]
	down := leader.HP <= 0
	if !down && !leader.PosAt.After(p.follow.corpse.downAt) {
		return holdStale
	}
	from := p.w.Self.Position(now)
	if p.mateOnFoot(from, at) {
		return holdOnFoot
	}
	t, near := p.nearestTown(at), p.nearestTown(from)
	switch {
	case t == nil || near == nil:
		return holdNoTown
	case *t == *near:
		return holdSameTown
	case p.onFoot(from, *t):
		return holdTownOnFoot
	}
	walker := p.follow.d.Walker
	if walker == nil {
		return holdNoWalker
	}
	here, ok := walker.Locate(from)
	if !ok {
		return holdOffNav
	}
	// dest is the town the trip goes to; the way back is counted from the leader's.
	dest, hold := p.townForLeader(here, at, *t, *near, now)
	if hold != holdNone {
		return hold
	}
	if recall.pending(p.w, now) && !p.gatekeeperInReach(here.At, now) {
		recall.due = true
		p.follow.recall = recall
		return holdRecall
	}
	if end := p.trip.EndedAt(); p.trip.Onward() == 0 && !end.IsZero() && now.Sub(end) < p.p.Travel.Gap {
		return holdGap
	}
	// kept is why a member that finds no trip stays: the leader's place is a corpse's,
	// or off the navigation, which the walking reach once covered at any range.
	kept := holdNone
	if down {
		kept = holdLeaderDead
	} else if _, ok := walker.Locate(at); !ok {
		kept = holdLeaderOffNav
	}
	if kept != holdNone && now.Before(p.follow.retry) {
		return kept
	}
	hops := p.trip.Onward()
	if !p.trip.PlanPath(here, now, []Point{dest}, botclient.StoreTownRadius) {
		why := p.whyNoTrip(here, now, dest, hops)
		if why.reason == noTripReach && recall.asked.IsZero() && p.recallReaches(from, dest) {
			p.follow.recall = townRecall{due: true, town: dest}
			return holdRecall
		}
		if kept != holdNone {
			return p.keepParty(now, kept)
		}
		p.leaveParty("no gatekeeper trip to its leader's town", why.fare, "reason", why.reason, "town", dest, "leader_town", *t, "at", from,
			"adena", view.Adena(p.w), "max_price", p.p.Travel.MaxPrice, "gatekeeper_distance", why.gatekeeper, "recalled", !recall.asked.IsZero())
		return holdNone
	}
	if back, ok := p.trip.WayBack(*t); !ok || p.trip.Price()+back > view.Adena(p.w) {
		if kept != holdNone {
			// A member that stays was on no trip: Travel.Gap must not hold it.
			p.trip.Unplan()
			return p.keepParty(now, kept)
		}
		fee := int32(p.trip.Price())
		p.trip.End(now, 0)
		p.leaveParty("the trip to its leader's town leaves it no way back to a spot of its level", fee, "town", dest, "leader_town", *t, "at", from, "adena", view.Adena(p.w))
		return holdNone
	}
	p.trip.FollowTrip()
	p.info("party: taking a gatekeeper to the bot leader's town", "town", dest, "leader_town", *t, "price", p.trip.Price())
	return holdNone
}
