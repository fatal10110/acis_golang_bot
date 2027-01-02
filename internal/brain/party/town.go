package party

import (
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// A member of a player's party in town (#941, docs/parties/players.md, "A player's
// party"). A bot following the leader of a party that is not its own bot party
// (playerLed) does its own town errands while it and its leader stand in one town
// (errand.LeashTown): it walks to any NPC of that town, not only one in sight, and
// holds no follow slot while an errand runs. Once its leader's place leaves that
// town (errand.LeashLeft) it finishes the step in flight (townStep), drops the rest
// of its errands (dropTownErrands) and follows; a leader in another town it reaches
// by gatekeeper (tripToLeaderTown). Out of town it follows as before. Bot parties
// keep their own rule (docs/parties/members.md, "Errands in a bot party").

const (
	// leaderRecallDelay is how long after its leader's teleport a member of a
	// player's party out of town reads its Scroll of Escape or asks /unstuck
	// (ChaseRecall): a player's reaction, not LeaderWait.
	leaderRecallDelay = 2 * time.Second
	// townTripRetry is how long a member of a player's party that found no
	// gatekeeper trip to its leader's town waits before it plans again.
	townTripRetry = time.Minute
	// scrollOfEscape is the Scroll of Escape's template id.
	scrollOfEscape int32 = 736
	// escapeRetry is how long a recall by scroll holds after its cast ended before
	// it is read again; storeStandSettle how long an item cast waits behind a stand
	// up (the server queues it, item_skill_cast.go itemAICastBusy). Copies of the
	// walker's and the supply trip's.
	escapeRetry      = 30 * time.Second
	storeStandSettle = 3 * time.Second
)

// townState is the member's hold on the town its errand runs in, and its trip to
// its leader's town.
type townState struct {
	// errand is the town a member of a player's party runs its town errand in
	// (homeTown), set while errandHeld.
	errand     Point
	errandHeld bool
	// leaderTownAt is when a member that found no gatekeeper trip to its leader's
	// town plans again.
	leaderTownAt time.Time
	// towns are the travel map's towns, read on first use.
	towns []Point
}

// playerLed reports whether the bot follows the leader of a party other than its
// own bot party: a player's, a GM's, or a room party's. It follows that leader
// (Orders.Followed, Follow.MaxDist), not a commander nor a roam.
func (p *Party) playerLed() bool {
	if !p.active() {
		return false
	}
	pt, s := &p.w.Party, &p.w.Self
	return pt.In() && pt.LeaderID != s.ObjectID && p.p.Follow.MaxDist > 0 && p.orders.Followed() == pt.LeaderID &&
		!view.InBotParty(p.w, view.Slot(p.cfg))
}

// travelTowns are the travel map's towns, none without a map.
func (p *Party) travelTowns() []Point {
	t := &p.follow.town
	if t.towns == nil && p.cfg.Travel != nil {
		t.towns = p.cfg.Travel.Towns()
	}
	return t.towns
}

// nearestTown is the town of the travel map nearest to at, none without a travel
// map or towns.
func (p *Party) nearestTown(at Point) *Point {
	towns := p.travelTowns()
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

// TownOf is the town at lies in (view.TownOf: the town zone of the travel map, then
// the circle of botclient.StoreTownRadius); false outside every town. It is the one
// test of being in town for the bot and for a party member's place, and partybuffer's
// Hooks.TownOf. Off, or with no travel map: false.
func (p *Party) TownOf(at Point) (Point, bool) {
	if !p.active() || p.cfg.Travel == nil {
		return Point{}, false
	}
	return view.TownOf(p.cfg.Travel, p.travelTowns(), at)
}

// inTown reports whether the bot stands in a town at now.
func (p *Party) inTown(now time.Time) bool {
	_, ok := p.TownOf(p.w.Self.Position(now))
	return ok
}

// escapeTown is the town a Scroll of Escape, /unstuck or a restart takes the bot
// standing at at to (Trip.EscapeTown, #1077); with no trip feature, the town
// nearest (the trip's own fallback), none without a travel map.
func (p *Party) escapeTown(at Point) *Point {
	if p.trip == nil {
		return p.nearestTown(at)
	}
	return p.trip.EscapeTown(at)
}

// mateAt is where party member id stands at now: in sight (seen), else where
// PartyMemberPosition last reported it; ok false for neither.
func (p *Party) mateAt(id int32, now time.Time) (at Point, seen, ok bool) {
	if o := p.w.Objects[id]; o != nil {
		return o.Position(now), true, true
	}
	if m := p.w.Party.Members[id]; m != nil && !m.PosAt.IsZero() {
		return m.Pos, false, true
	}
	return Point{}, false, false
}

// homeTown is the town a member of a player's party stands in at now, for its
// leash (TownLeash, SpawnWalk): the town of its place (TownOf), else, out of every
// town on a town errand it started in one (holdErrandTown), that town. A walk to
// that town's NPC that leaves the town's edge on its way, round by a gate (#894),
// keeps its leash and so its errand: a boundary crossing alone flips neither
// (#974).
func (p *Party) homeTown(now time.Time) (Point, bool) {
	if t, ok := p.TownOf(p.w.Self.Position(now)); ok {
		return t, true
	}
	if t := &p.follow.town; t.errandHeld && p.townErrandUp() {
		return t.errand, true
	}
	return Point{}, false
}

// holdErrandTown keeps the town a member of a player's party runs its town errand
// in (homeTown): set when an errand runs and it stands with its leader in that town
// (LeashTown), kept while the errand runs, cleared when it ends or the bot is no
// such member. It runs ahead of the rules (TownTick).
func (p *Party) holdErrandTown(now time.Time) {
	t := &p.follow.town
	if !p.playerLed() || !p.townErrandUp() {
		t.errandHeld = false
		return
	}
	if t.errandHeld {
		return
	}
	if town, ok := p.TownOf(p.w.Self.Position(now)); ok && p.TownLeash(now) == errand.LeashTown {
		t.errand, t.errandHeld = town, true
	}
}

// TownLeash reads where the bot stands toward its leader's town at now: its own
// place and its leader's, in sight or last reported (mateAt). It is errand.Party's
// answer. Off: errand.LeashNone, the rules as before.
func (p *Party) TownLeash(now time.Time) errand.Leash {
	if !p.playerLed() {
		return errand.LeashNone
	}
	home, ok := p.homeTown(now)
	if !ok {
		return errand.LeashNone
	}
	lead := p.w.Party.LeaderID
	at, _, ok := p.mateAt(lead, now)
	if v := p.death.Watch(); v.Teleported && !v.Seen && v.ID == lead {
		// Teleported away: only a report since tells where it went.
		m := p.w.Party.Members[v.ID]
		if m == nil || !m.PosAt.After(v.Lost) {
			return errand.LeashLeft
		}
	}
	if !ok {
		return errand.LeashNone
	}
	if t, ok := p.TownOf(at); ok && t == home {
		return errand.LeashTown
	}
	return errand.LeashLeft
}

// SpawnWalk is the test of the NPC spawns the bot may walk to out of sight at now:
// any for a bot that is no member of a player's party (playerLed), else only those
// of the town it and its leader stand in (LeashTown), none elsewhere: such a member
// stays with its party (rule 1, #941). It is errand.Party's answer. Off: every
// spawn.
func (p *Party) SpawnWalk(now time.Time) func(Point) bool {
	if !p.playerLed() {
		return func(Point) bool { return true }
	}
	if p.TownLeash(now) != errand.LeashTown {
		return func(Point) bool { return false }
	}
	home, _ := p.homeTown(now)
	return func(at Point) bool {
		t, ok := p.TownOf(at)
		return ok && t == home
	}
}

// townErrand reports whether a member of a player's party runs an errand in its
// leader's town at now: rule "follow" then holds no slot. It holds the turn only for
// an errand whose rule runs above it (belowOnly): holding it for one that runs
// below would freeze the member, so Follow leaves the turn to that visit.
func (p *Party) townErrand(now time.Time) bool {
	return p.townErrandUp() && p.TownLeash(now) == errand.LeashTown
}

// belowOnly reports whether the errands that hold the member in town are only
// visits whose rule runs below "follow" (the Newbie Guide's and Seven Signs'): no
// town errand above it and no arena trip (the arena trip, an errand above
// "follow" that the kernel's list does not carry, would take the turn first).
func (p *Party) belowOnly() bool {
	d := &p.follow.d
	if d.Errands == nil || p.hooks.ArenaTrip != nil && p.hooks.ArenaTrip() {
		return false
	}
	below := false
	for _, e := range d.Errands() {
		if e == nil || !e.Active() || !e.Town() {
			continue
		}
		if !errand.RunsBelow(e) {
			return false
		}
		below = true
	}
	return below
}

// BelowHold names the visits below "follow" (the Newbie Guide's, Seven Signs')
// that hold a member of a player's party in its leader's town at now: the rows of
// their errands, empty when the member follows, or another town errand has the
// turn. While it names a visit, rule "follow" leaves the turn to that visit's rule,
// and the rows below it (the other visit, travel, spot, farm, goal, idle) are kept
// from the turn, the decision in which the visit gives up included: the member
// stays in town until the visit is over and walks after its leader then.
func (p *Party) BelowHold(now time.Time) []string {
	if !p.active() || p.follow.d.Walker == nil || !p.followsLeader() || !p.townErrand(now) || !p.belowOnly() {
		return nil
	}
	var rows []string
	for _, e := range p.follow.d.Errands() {
		if e != nil && e.Active() && e.Town() {
			rows = append(rows, e.Name())
		}
	}
	return rows
}

// townErrandUp reports whether a town errand runs, no gatekeeper trip with it: the
// kernel's errand fact (Town is never set while a gatekeeper trip is under way) or
// the arena trip, which the same gatekeeper trip excludes. The Newbie Guide's and
// Seven Signs' visits count (belowOnly).
func (p *Party) townErrandUp() bool {
	d := &p.follow.d
	up := d.Errand != nil && d.Errand().Town || p.hooks.ArenaTrip != nil && p.hooks.ArenaTrip()
	return up && !p.trip.Active()
}

// endOwnVisits ends what a bot that became a member of a player's party
// (playerLed) started on its own under a rule below "follow" and cannot hold: a
// Newbie Guide or Seven Signs visit when the bot is not in its leader's town (the
// leash is none or left: rule "follow" takes the turn from now on, the visit's rule
// does not run, so a click or an open page in flight would never be answered or
// closed) or has karma (the rows are skipped, so a visit left up would hold the
// member in town for nothing), and a gatekeeper trip that is neither its
// leader's (Trip.Follow) nor one a rule above "follow" owns (a supply or arena
// trip, or the trainer errand's hop). Left on, a stale trip would also bar its
// leader's trip and the trip to its leader's town (tripToLeaderTown). No NPC is
// shunned for it. A visit in the leader's town stays: it holds the member there
// until it ends. Present twin: botclient's party_town.go endOwnVisits ends a
// Newbie Guide visit always (#1519).
func (p *Party) endOwnVisits(now time.Time) {
	if d := &p.follow.d; d.Errands != nil && (p.w.Self.Karma > 0 || p.TownLeash(now) != errand.LeashTown) {
		for _, e := range d.Errands() {
			if e != nil && e.Active() && errand.RunsBelow(e) {
				e.Drop()
			}
		}
	}
	if p.ownTrip() {
		p.info("party: a player's party member ends its own gatekeeper trip")
		p.trip.End(now, 0)
	}
}

// ownTrip reports whether a gatekeeper trip of the bot's own is on: neither its
// leader's (Trip.Follow) nor one a rule above "follow" owns (a supply or arena
// trip, or the trainer errand's hop).
func (p *Party) ownTrip() bool {
	d := &p.follow.d
	return p.trip.Active() && !p.trip.Follow() && !d.SupplyTrip.Active() &&
		!(p.hooks.ArenaTrip != nil && p.hooks.ArenaTrip()) && !d.Training.HopDriving()
}

// townStep reports whether a step of a town errand is in flight at now: a cast, an
// open trade, a gear UseItem awaiting its answer, an NPC visit whose page is open
// or whose click awaits its answer, the supply trip's gatekeeper visit included,
// or a supply trip's Scroll of Escape read: the teleport asked of the gatekeeper or
// the recall lands the bot in town, which ends the trip. It finishes before a
// member whose leader left town drops its errands.
func (p *Party) townStep(now time.Time) bool {
	d := &p.follow.d
	if p.w.Self.Casting(now) || p.w.Trade.Open() || now.Before(d.Gear.Until()) {
		return true
	}
	if d.SupplyTrip.Active() {
		if d.SupplyTrip.Escaping(now) {
			return true
		}
		if te := p.trip.Errand(nil); te != nil && p.visitInFlight(te, now) {
			return true
		}
	}
	if d.Errands == nil {
		return false
	}
	for _, e := range d.Errands() {
		if e != nil && e.Town() && p.visitInFlight(e, now) {
			return true
		}
	}
	return false
}

// visitInFlight reports whether a visit of e is in flight at now.
func (p *Party) visitInFlight(e errand.Errand, now time.Time) bool {
	for _, v := range e.Visits() {
		if v.InFlight(now) {
			return true
		}
	}
	return false
}

// TownTick runs ahead of the rules: a member of a player's party standing in a town
// its leader left (LeashLeft), or on its leader's gatekeeper trip (PartyTrip), no
// step in flight (townStep), drops its town errands and, its leader standing in
// another town, plans a gatekeeper trip there. It reports whether the errands
// marked stays wait this turn: rule "follow" takes the member after its leader.
// Pacing: it sends nothing; the trip it plans is run by rule "travel". Off: false.
func (p *Party) TownTick(now time.Time) bool {
	if !p.active() {
		return false
	}
	p.holdErrandTown(now)
	if !p.playerLed() {
		return false
	}
	p.endOwnVisits(now)
	trip := p.PartyTrip()
	if !trip && p.TownLeash(now) != errand.LeashLeft || p.townStep(now) {
		return false
	}
	p.dropTownErrands()
	if !trip {
		p.tripToLeaderTown(now)
	}
	return true
}

// dropTownErrands ends every town errand, as a teleport that cut it short would:
// each errand's Drop ends its NPC visit, shuns no NPC, and the next visit is due
// when the member stands in its leader's town again; a supply trip ends with the
// gatekeeper trip it carries, no give-up recorded, a running warehouse request ends
// unreachable (it went out to no keeper). The present brain ends the market visit
// the same way (market.active(), #1465); the market errand, once on the new brain,
// reports Town(), ends its visit in Drop and shows the awaited click in Visits().
// The errands the kernel lists are all dropped.
func (p *Party) dropTownErrands() {
	if p.follow.d.Errands == nil {
		return
	}
	for _, e := range p.follow.d.Errands() {
		if e != nil && e.Town() {
			e.Drop()
		}
	}
}

// tripToLeaderTown plans the gatekeeper trip of a member of a player's party to the
// town its leader stands in, out of its walking reach (onFoot), as its leader's
// gatekeeper trip (Trip.FollowTrip): rules "leader" and "follow" leave it to rule
// "travel", which lands it there. The trip's fare is within Travel.MaxPrice and the
// adena carried (Trip.PlanPath); with none, it follows on foot, and plans again
// after townTripRetry.
func (p *Party) tripToLeaderTown(now time.Time) {
	t := &p.follow.town
	if p.cfg.Travel == nil || p.trip == nil || p.trip.Active() || now.Before(t.leaderTownAt) || p.follow.d.Walker == nil {
		return
	}
	at, _, ok := p.mateAt(p.w.Party.LeaderID, now)
	if !ok {
		return
	}
	town, ok := p.TownOf(at)
	from := p.w.Self.Position(now)
	if !ok || p.onFoot(from, town) {
		return
	}
	here, ok := p.follow.d.Walker.Locate(from)
	if !ok || !p.trip.PlanPath(here, now, []Point{town}, botclient.StoreTownRadius) {
		t.leaderTownAt = now.Add(townTripRetry)
		return
	}
	p.trip.FollowTrip()
	p.info("party: taking a gatekeeper to the leader's town", "town", town)
}

// onFoot reports whether the bot at at is in walking reach of town: within
// Spots.MaxTravel in straight line, as the trip search walks, and both ends on the
// navigation in one SCC (Spots.NavDistance). Farther it is never on foot; within,
// off the navigation the walker decides.
func (p *Party) onFoot(at, town Point) bool {
	return p.inReach(at, town) && p.walks(at, town, p.locatePlace)
}

// mateOnFoot is onFoot for the place of a party mate, which the place table never
// keeps (nav.Hierarchy.LocatePlace never evicts).
func (p *Party) mateOnFoot(at, mate Point) bool {
	return p.inReach(at, mate) && p.walks(at, mate, p.follow.d.Walker.Locate)
}

// inReach reports whether to is within Spots.MaxTravel of at in straight line.
func (p *Party) inReach(at, to Point) bool {
	reach := int64(p.p.Spots.MaxTravel)
	return horizontal2(at, to) <= reach*reach
}

// walks reports whether the navigation, where it knows both ends, leads from at to
// to; locate is how to's place is found.
func (p *Party) walks(at, to Point, locate func(Point) (walk.NavPoint, bool)) bool {
	w := p.follow.d.Walker
	if w == nil || w.Nav() == nil {
		return true
	}
	from, ok := w.Locate(at)
	if !ok {
		return true
	}
	dest, ok := locate(to)
	if !ok {
		return true
	}
	_, ok = p.spots.NavDistance(from, dest)
	return ok
}

// locatePlace is the walker's Locate for a static place, the same for every bot (a
// town's gatekeeper): the hierarchy's place table answers it after the first time.
func (p *Party) locatePlace(at Point) (walk.NavPoint, bool) {
	w := p.follow.d.Walker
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

// ChaseRecall reports whether a member of a player's party recalls after its leader
// at now (death's rule "leader", Hooks.ChaseRecall): its leader teleported away
// (the watch's Teleported, not seen since) to a town (Landing: a recall or a
// restart; a teleport into the field is left to the report and the wait),
// leaderRecallDelay ago, the member out of town and not yet landed, not on its
// leader's gatekeeper trip (PartyTrip) nor short of its fee (Broke), and it can
// recall: a Scroll of Escape it may read (view.SafeToEscape) when its own escape
// town (Trip.EscapeTown) is the town the leader landed in, else /unstuck the
// server has not refused and the escape breaker allows. A leader lying dead in
// sight never got here: the bot sits by its body for its resurrection, and its
// restart in town is the teleport.
//
// The scroll is asked only on a match because it is a RECALL skill the server
// lands at the restart point of the region the caller stands in
// (restartpoint.Resolver.Town), not at the leader's. /unstuck lands there too, and
// that is the point (#1225): a member of another town goes to its own town the way
// it goes with no scroll, and from there TownTick plans the gatekeeper trip to the
// leader's town (a member in the field has no town leash, so it would never plan
// one). Off: neither.
func (p *Party) ChaseRecall(now time.Time) (scroll, ok bool) {
	if !p.playerLed() {
		return false, false
	}
	v := p.death.Watch()
	if !v.Teleported || v.Seen || v.Home || v.Broke || p.PartyTrip() || now.Sub(v.Lost) < leaderRecallDelay || p.inTown(now) {
		return false, false
	}
	town, ok := p.TownOf(v.Landing)
	if !ok {
		return false, false
	}
	own := p.escapeTown(p.w.Self.Position(now))
	if _, has := p.w.Inventory.ByTemplate(scrollOfEscape); has && own != nil && *own == town && view.SafeToEscape(p.w, now) {
		return true, true
	}
	esc := p.follow.d.Escape
	return false, !v.Refused && !(esc != nil && esc.Open(now))
}

// RecallAfterLeader is the next step of a member's recall after its leader
// (ChaseRecall) by Scroll of Escape: it stands up, waits out a cast or a stand-up
// (the server queues an item cast behind them, item_skill_cast.go itemAICastBusy),
// reads the scroll once, and holds while the recall casts and escapeRetry after it,
// when it reads it again. One UseItem per escapeRetry; the item's own gate
// (network/item_use_gate.go) is the server's. Off: no action.
func (p *Party) RecallAfterLeader(now time.Time) Action {
	if !p.active() {
		return Action{}
	}
	v, s := p.death.Watch(), &p.w.Self
	switch {
	case !v.ScrollAt.IsZero() && (s.Casting(now) || now.Sub(escapeWait(v.ScrollAt, s.CastEnd())) < escapeRetry):
		return Action{}
	case s.Sitting:
		return p.stand(now)
	case s.Casting(now) || now.Sub(p.stoodAt()) < storeStandSettle:
		return Action{}
	}
	it, _ := p.w.Inventory.ByTemplate(scrollOfEscape)
	return view.UseItemAction(it)
}

// escapeWait is when the wait for a recall asked at asked counts from: the end of
// the recall cast when one ran after it, else when it was asked.
func escapeWait(asked, castEnd time.Time) time.Time {
	if castEnd.After(asked) {
		return castEnd
	}
	return asked
}

// stoodAt is when the bot last stood up, the zero time for never.
func (p *Party) stoodAt() time.Time {
	if p.follow.d.StoodAt == nil {
		return time.Time{}
	}
	return p.follow.d.StoodAt()
}

// LeaderReported reports whether a member of a player's party, its leader
// teleported away, knows where the leader is since: a PartyMemberPosition after the
// loss. Rule "follow" walks it there (or rule "travel" takes it by gatekeeper,
// tripToLeaderTown); a member short of its leader's fee (Broke) waits out the loss
// instead. Off: false.
func (p *Party) LeaderReported() bool {
	if !p.playerLed() {
		return false
	}
	v := p.death.Watch()
	if !v.Teleported || v.Broke {
		return false
	}
	m := p.w.Party.Members[v.ID]
	return m != nil && m.PosAt.After(v.Lost)
}

// info logs at INFO, nothing for a brain with no logger.
func (p *Party) info(msg string, args ...any) {
	if l := p.follow.d.Log; l != nil {
		l.Info(msg, args...)
	}
}
