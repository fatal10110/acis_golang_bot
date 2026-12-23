package party

import (
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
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

// playerLed reports whether the bot follows the leader of a player's party.
func (p *Party) playerLed() bool {
	pt, s := &p.w.Party, &p.w.Self
	return pt.In() && pt.LeaderID != s.ObjectID && p.p.Follow.MaxDist > 0 && p.orders.Followed() == pt.LeaderID &&
		!view.InBotParty(p.w, p.slot())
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
	if p.active() && p.botJoinMember() && p.side.ownTrip() {
		p.side.logger().Info("party: a bot party member ends its own gatekeeper trip")
		p.trip.End(now, 0)
	}
}

// ownTrip reports whether a gatekeeper trip of the bot's own is on: neither its
// leader's (Trip.Follow) nor one a rule above "follow" owns (a supply or arena trip).
func (s *spotSide) ownTrip() bool {
	p := s.p
	return p.trip.Active() && !p.trip.Follow() && !s.d.SupplyTrip.Active() && !(p.hooks.ArenaTrip != nil && p.hooks.ArenaTrip()) &&
		!s.d.Training.HopDriving()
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
	p.side.logger().Info("party trip: cannot follow the player leader", "why", why, "fee", fee)
	p.death.MarkBroke()
}

// leaveParty takes a join member that cannot follow its leader's gatekeeper trip out of
// its bot party: it clears its slot (Status.PartyLeft "left", so the organizer drops it)
// and withdraws, and forgets its leader, so it neither whispers it nor casts /unstuck
// for it (D29); it plays solo.
func (p *Party) leaveParty(why string, fee int32) {
	p.side.logger().Info("party trip: leaving the party", "why", why, "fee", fee)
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
// sight and out of the member's walking reach (onFoot), so a member walking with its
// leader across the line between two towns' cells takes none, the town is out of that
// reach too, and its leader is not lost (a teleport the member answers under rule
// "leader"), the member not carried (its leader takes it, #946) nor on a supply or arena
// trip. A gatekeeper trip of its own (one it planned before it joined) ended on joining
// (EndJoinTrip); within Travel.Gap of that end it waits. The trip is the leader's
// gatekeeper trip to the member's rules (Trip.FollowTrip): rules "leader" and "follow"
// leave it to rule "travel", which lands it there, and rule "follow" walks it to its
// leader from the landing. No path whose fares (within Travel.MaxPrice) its adena pays, a
// fare that leaves its way back from there to a spot of its level unpaid (Trip.WayBack,
// #915), karma, or the server's refusal (rule "travel") takes it out of the party
// (leaveParty, slot cleared "left"). The trip's bypasses are rule "travel"'s, spaced as
// every gatekeeper trip's; it plans none within Travel.Gap of the last but the next
// teleport of its path. It is the kernel's call "tripToBotLeader". Off: nothing.
func (p *Party) TripToBotLeader(now time.Time) {
	if !p.active() {
		return
	}
	s := &p.side
	if p.cfg.Travel == nil || !p.botJoinMember() || p.trip.Follow() || s.d.SupplyTrip.Active() ||
		p.hooks.ArenaTrip != nil && p.hooks.ArenaTrip() || s.strand.carried || !p.death.Watch().Lost.IsZero() {
		return
	}
	at, seen, ok := s.mateAt(p.w.Party.LeaderID, now)
	if !ok || seen {
		return
	}
	from := p.w.Self.Position(now)
	if s.onFoot(from, at) {
		return
	}
	t, near := s.nearestTown(at), s.nearestTown(from)
	if t == nil || near == nil || *t == *near || s.onFoot(from, *t) {
		return
	}
	walker := s.d.Walker
	if walker == nil {
		return
	}
	here, ok := walker.Locate(from)
	if !ok {
		return
	}
	if end := p.trip.EndedAt(); p.trip.Onward() == 0 && !end.IsZero() && now.Sub(end) < p.p.Travel.Gap {
		return
	}
	if !p.trip.PlanPath(here, now, []Point{*t}, botclient.StoreTownRadius) {
		p.leaveParty("no gatekeeper trip its adena pays to its leader's town", 0)
		return
	}
	if back, ok := p.trip.WayBack(*t); !ok || p.trip.Price()+back > view.Adena(p.w) {
		fee := int32(p.trip.Price())
		p.trip.End(now, 0)
		p.leaveParty("the trip to its leader's town leaves it no way back to a spot of its level", fee)
		return
	}
	p.trip.FollowTrip()
	s.logger().Info("party: taking a gatekeeper to the bot leader's town", "town", *t, "price", p.trip.Price())
}

// travelTowns are the travel map's towns, none without a map.
func (s *spotSide) travelTowns() []Point {
	if s.towns == nil && s.p.cfg.Travel != nil {
		s.towns = s.p.cfg.Travel.Towns()
	}
	return s.towns
}

// nearestTown is the town of the travel map nearest to at, none without a travel map or
// towns.
func (s *spotSide) nearestTown(at Point) *Point {
	towns := s.travelTowns()
	var best *Point
	for i := range towns {
		if best == nil || botclient.Dist2D(at, towns[i]) < botclient.Dist2D(at, *best) {
			best = &towns[i]
		}
	}
	if best == nil {
		return nil
	}
	t := *best
	return &t
}

// mateAt is where party member id stands at now: in sight (seen), else where
// PartyMemberPosition last reported it; ok false for neither.
func (s *spotSide) mateAt(id int32, now time.Time) (at Point, seen, ok bool) {
	if o := s.p.w.Objects[id]; o != nil {
		return o.Position(now), true, true
	}
	if m := s.p.w.Party.Members[id]; m != nil && !m.PosAt.IsZero() {
		return m.Pos, false, true
	}
	return Point{}, false, false
}

// onFoot reports whether the bot at at is in walking reach of town: both on the navigation,
// in one SCC (Spots.NavDistance) and within Spots.MaxTravel in straight line, as the trip
// search walks. Off the navigation the walker decides.
func (s *spotSide) onFoot(at, town Point) bool {
	w := s.d.Walker
	if w == nil || w.Nav() == nil {
		return true
	}
	from, ok := w.Locate(at)
	if !ok {
		return true
	}
	to, ok := s.locatePlace(town)
	if !ok {
		return true
	}
	reach := int64(s.p.p.Spots.MaxTravel)
	if sqDist(at, town) > reach*reach {
		return false
	}
	_, ok = s.p.spots.NavDistance(from, to)
	return ok
}

// locatePlace is the walker's Locate for a static place, the same for every bot (a town's
// gatekeeper): the hierarchy's place table answers it after the first time.
func (s *spotSide) locatePlace(at Point) (walk.NavPoint, bool) {
	w := s.d.Walker
	cell, ok := w.Plan().Locate(location.Location{X: int(at.X), Y: int(at.Y), Z: int(at.Z)})
	if !ok {
		return walk.NavPoint{}, false
	}
	m, err := w.Nav().Hier.LocatePlace(cell)
	if err != nil {
		return walk.NavPoint{}, false
	}
	at.Z = int32(cell.Z)
	return walk.NavPoint{At: at, M: m}, true
}
