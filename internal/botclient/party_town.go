package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// A member of a player's party in town (#941, docs/parties/players.md, "A
// player's party"). A bot following the leader of a party that is not its
// own bot party (playerLed) does its own town errands while it and its
// leader stand in one town (leashTown): it walks to any NPC of that town,
// not only one in sight, and holds no follow slot while an errand runs.
// Once its leader's place leaves that town (leashLeft) it finishes the step
// in flight (townStep), drops the rest of its errands (dropTownErrands) and
// follows; a leader in another town it reaches by gatekeeper
// (tripToLeaderTown). Out of town it follows as before. Bot parties keep
// their own rule (docs/parties/members.md, "Errands in a bot party").

const (
	// leaderRecallDelay is how long after its leader's teleport a member
	// of a player's party out of town reads its Scroll of Escape or asks
	// /unstuck (chaseRecall): a player's reaction, not LeaderWait.
	leaderRecallDelay = 2 * time.Second
	// townTripRetry is how long a member of a player's party that found
	// no gatekeeper trip to its leader's town waits before it plans again.
	townTripRetry = time.Minute
)

// townLeash is where a member of a player's party stands toward its
// leader's town (townLeash).
type townLeash uint8

const (
	// leashNone: not a member of a player's party, out of town, or its
	// leader's place unknown: the rules as before.
	leashNone townLeash = iota
	// leashTown: it and its leader stand in one town (rule 1).
	leashTown
	// leashLeft: it stands in a town its leader's place is outside of
	// (rule 2), in the field or in another town.
	leashLeft
)

// playerLed reports whether the bot follows the leader of a party other
// than its own bot party (inBotParty): a player's, a GM's, or a room
// party's. It follows that leader (followed, Follow.MaxDist), not a
// commander nor a roam.
func (b *Brain) playerLed() bool {
	p, s := &b.world.Party, &b.world.Self
	return p.In() && p.LeaderID != s.ObjectID && b.persona.Follow.MaxDist > 0 && b.followed() == p.LeaderID && !b.inBotParty()
}

// townOf is the town at lies in: the town of the travel map (a
// gatekeeper's place, travelTowns) whose town zone (zones/TownZone.xml,
// Zones.Towns) holds at's ground plan, else the one nearest to at
// (nearestTown) within storeTownRadius; false outside every town. The
// zone carries a town past the circle where it reaches farther (Gludio's
// west part: its gates stand 4,000 and more from its gatekeeper, #974);
// the circle still holds where it reaches past the zone, and for a town
// with no zone or a map loaded with none. It is the one test of being in
// town for the bot (inTown) and for a party member's place (townAt).
func (b *Brain) townOf(at Point) (Point, bool) {
	if b.cfg.Travel != nil {
		for _, z := range b.cfg.Travel.zones.Towns {
			if !z.HoldsXY(at.X, at.Y) {
				continue
			}
			if t, ok := zoneTown(z, b.travelTowns(), at); ok {
				return t, true
			}
		}
	}
	t := b.nearestTown(at)
	if t == nil || Dist2D(at, *t) > StoreTownRadius {
		return Point{}, false
	}
	return *t, true
}

// zoneTown is the town of towns that zone z holds nearest to at; false
// for a zone that holds none (a town zone with no gatekeeper).
func zoneTown(z datapack.Zone, towns []Point, at Point) (Point, bool) {
	var best Point
	found := false
	for _, t := range towns {
		if z.HoldsXY(t.X, t.Y) && (!found || Dist2D(at, t) < Dist2D(at, best)) {
			best, found = t, true
		}
	}
	return best, found
}

// homeTown is the town a member of a player's party stands in at now, for
// its leash (townLeash, spawnWalk): the town of its place (townOf), else,
// out of every town on a town errand it started in one (holdErrandTown),
// that town. A walk to that town's NPC that leaves the town's edge on its
// way, round by a gate (#894), keeps its leash and so its errand: a
// boundary crossing alone flips neither (#974).
func (b *Brain) homeTown(now time.Time) (Point, bool) {
	if t, ok := b.townOf(b.world.Self.Position(now)); ok {
		return t, true
	}
	if b.errandHeld && b.townErrandUp() {
		return b.errandTown, true
	}
	return Point{}, false
}

// holdErrandTown keeps the town a member of a player's party runs its town
// errand in (homeTown): set when an errand runs and it stands with its
// leader in that town (leashTown), kept while the errand runs, cleared
// when it ends or the bot is no such member. It runs ahead of the rules
// (playerTownTick).
func (b *Brain) holdErrandTown(now time.Time) {
	if !b.playerLed() || !b.townErrandUp() {
		b.errandHeld = false
		return
	}
	if b.errandHeld {
		return
	}
	if t, ok := b.townOf(b.world.Self.Position(now)); ok && b.townLeash(now) == leashTown {
		b.errandTown, b.errandHeld = t, true
	}
}

// townLeash reads where the bot stands toward its leader's town at now:
// its own place and its leader's, in sight or last reported (mateAt).
func (b *Brain) townLeash(now time.Time) townLeash {
	if !b.playerLed() {
		return leashNone
	}
	home, ok := b.homeTown(now)
	if !ok {
		return leashNone
	}
	at, _, ok := b.mateAt(b.world.Party.LeaderID, now)
	if v := &b.lead; v.teleported && !v.seen && v.id == b.world.Party.LeaderID {
		// Teleported away: only a report since tells where it went.
		m := b.world.Party.Members[v.id]
		if m == nil || !m.PosAt.After(v.lost) {
			return leashLeft
		}
	}
	if !ok {
		return leashNone
	}
	if t, ok := b.townOf(at); ok && t == home {
		return leashTown
	}
	return leashLeft
}

// spawnWalk is the test of the NPC spawns the bot may walk to out of sight
// at now: any for a bot that is no member of a player's party (playerLed),
// else only those of the town it and its leader stand in (leashTown), none
// elsewhere: such a member stays with its party (rule 1, #941).
func (b *Brain) spawnWalk(now time.Time) func(Point) bool {
	if !b.playerLed() {
		return func(Point) bool { return true }
	}
	if b.townLeash(now) != leashTown {
		return func(Point) bool { return false }
	}
	home, _ := b.homeTown(now)
	return func(at Point) bool {
		t, ok := b.townOf(at)
		return ok && t == home
	}
}

// townErrand reports whether a member of a player's party runs an errand in
// its leader's town at now: rule "follow" then holds no slot. Only the
// errands whose rules run above "follow" count (onErrand less the Newbie
// Guide visit and any gatekeeper trip, which rules "newbie" and "travel"
// below it run): holding the turn for one of those would freeze the member.
func (b *Brain) townErrand(now time.Time) bool {
	return b.townErrandUp() && b.townLeash(now) == leashTown
}

// townErrandUp reports whether an errand whose rule runs above "follow"
// runs (townErrand), no gatekeeper trip with it.
func (b *Brain) townErrandUp() bool {
	upper := b.errandRunning() || b.train.npc != 0 || b.shop.v.active() || b.class.v.active() ||
		b.dyes.v.active() || b.supplyTrip.active() || b.pvp.arena.active() || b.round.phase != roundIdle
	return upper && !b.trip.v.active()
}

// endOwnVisits ends what a bot that became a member of a player's party
// (playerLed) started on its own under a rule below "follow", which takes
// the turn from now on: a Newbie Guide visit, and a gatekeeper trip that is
// neither its leader's (travelTrip.follow) nor one a rule above "follow"
// owns (a supply or arena trip). Left on, a stale trip would also bar its
// leader's trip (partyTripEvent) and the trip to its leader's town
// (tripToLeaderTown). No NPC is shunned for it.
func (b *Brain) endOwnVisits(now time.Time) {
	if b.newbie.v.active() {
		b.newbie.v = npcVisit{}
	}
	if b.ownTrip() {
		b.log.Info("party: a player's party member ends its own gatekeeper trip")
		b.trip.end(now, 0)
	}
}

// ownTrip reports whether a gatekeeper trip of the bot's own is on: neither
// its leader's (travelTrip.follow) nor one a rule above "follow" owns (a
// supply or arena trip, or the trainer errand's hop).
func (b *Brain) ownTrip() bool {
	tr := &b.trip
	return tr.v.active() && !tr.follow && !b.supplyTrip.active() && !b.pvp.arena.active() && !b.train.hop.driving()
}

// townVisits are the NPC visits of the errands a member of a player's
// party runs in town, the market's (marketVisit) apart.
func (b *Brain) townVisits() []*npcVisit {
	return []*npcVisit{&b.train.v, &b.train.walk, &b.shop.v, &b.shadow.v, &b.exchange.v, &b.dyes.v, &b.wh.v, &b.class.v}
}

// townStep reports whether a step of a town errand is in flight at now: a
// cast, an open trade, a gear UseItem awaiting its answer, an NPC
// visit whose page is open or whose click awaits its answer, the market's
// click awaiting its answer (marketVisit.waitUntil: its visit is no
// npcVisit, so townVisits does not list it), the supply
// trip's gatekeeper visit included, or a supply trip's Scroll of Escape read:
// the teleport asked of the gatekeeper or the recall lands the bot in town,
// which ends the trip (supplyTrip.teleported). It finishes
// before a member whose leader left town drops its errands.
func (b *Brain) townStep(now time.Time) bool {
	if b.world.Self.Casting(now) || b.world.Trade.Open() || now.Before(b.gear.until) {
		return true
	}
	if t, v := &b.supplyTrip, &b.trip.v; t.active() && (!t.escapeAt.IsZero() || v.active() && (v.opened || now.Before(v.waitUntil))) {
		return true
	}
	if m := &b.market; m.active() && now.Before(m.waitUntil) {
		return true
	}
	for _, v := range b.townVisits() {
		if v.active() && (v.opened || now.Before(v.waitUntil)) {
			return true
		}
	}
	return false
}

// playerTownTick runs ahead of the rules: a member of a player's party
// standing in a town its leader left (leashLeft), or on its leader's
// gatekeeper trip (partyTrip), no step in flight (townStep), drops its town
// errands and, its leader standing in another town, plans a gatekeeper trip
// there. It reports whether the errands
// marked stays wait this turn: rule "follow" takes the member after its
// leader.
func (b *Brain) playerTownTick(now time.Time) bool {
	b.holdErrandTown(now)
	if !b.playerLed() {
		return false
	}
	b.endOwnVisits(now)
	trip := b.partyTrip()
	if !trip && b.townLeash(now) != leashLeft || b.townStep(now) {
		return false
	}
	b.dropTownErrands(now)
	if !trip {
		b.tripToLeaderTown(now)
	}
	return true
}

// dropTownErrands ends every town errand's NPC visit running, as a
// teleport that cut it short would: no NPC is shunned for it, and the
// next visit is due when the member stands in its leader's town again. A
// supply trip ends with the gatekeeper trip it carries (supplyTrip.gate), the
// next one due after supplyTripGap, no give-up recorded.
// A running warehouse request ends unreachable (WarehouseUnreachable): it
// went out to no keeper.
func (b *Brain) dropTownErrands(now time.Time) {
	if t := &b.train; t.npc != 0 || t.v.active() || t.walk.active() {
		t.reset()
	}
	b.shop.teleported(now, false)
	if b.market.active() {
		b.market.end(now, 0)
	}
	if b.shadow.v.active() {
		b.shadow.end(now, 0)
	}
	if b.exchange.v.active() {
		b.exchange.end(now, 0)
	}
	if b.dyes.v.active() {
		b.dyes.end()
	}
	if b.wh.running {
		b.wh.fail(WarehouseUnreachable, 0, now)
	}
	if t := &b.supplyTrip; t.active() {
		if t.gate && b.trip.v.active() {
			b.trip.end(now, 0)
		}
		t.end(now)
	}
	if c := &b.class; c.v.active() {
		c.v, c.menu, c.asked = npcVisit{}, false, false
	}
}

// tripToLeaderTown plans the gatekeeper trip of a member of a player's
// party to the town its leader stands in, out of its walking reach
// (onFoot), as its leader's gatekeeper trip (travelTrip.follow): rules
// "leader" and "follow" leave it to rule "travel", which lands it there.
// The trip's fare is within Travel.MaxPrice and the adena carried
// (planPath); with none, it follows on foot, and plans again after
// townTripRetry.
func (b *Brain) tripToLeaderTown(now time.Time) {
	tr := &b.trip
	if b.cfg.Travel == nil || tr.v.active() || now.Before(tr.leaderTownAt) {
		return
	}
	at, _, ok := b.mateAt(b.world.Party.LeaderID, now)
	if !ok {
		return
	}
	t, ok := b.townOf(at)
	from := b.world.Self.Position(now)
	if !ok || b.onFoot(from, t) {
		return
	}
	here, ok := b.locate(from)
	if !ok || !b.planPath(here, now, []Point{t}, StoreTownRadius) {
		tr.leaderTownAt = now.Add(townTripRetry)
		return
	}
	tr.follow = true
	b.log.Info("party: taking a gatekeeper to the leader's town", "town", t)
}

// chaseRecall reports whether a member of a player's party recalls after
// its leader at now (ruleLeader): its leader teleported away
// (leaderWatch.teleported, not seen since) to a town (leaderWatch.landing:
// a recall or a restart; a teleport into the field is left to the report
// and the wait), leaderRecallDelay ago, the member out of town and not yet
// landed, not on its leader's gatekeeper
// trip (partyTrip) nor short of its fee (leaderWatch.broke), and it can
// recall: a Scroll of Escape it may read (safeToEscape) when its own escape town
// (escapeTown) is the town the leader landed in, else /unstuck the
// server has not refused and the escape breaker allows. A leader lying
// dead in sight never got here: the bot sits by its body (byLeaderBody)
// for its resurrection, and its restart in town is the teleport.
func (b *Brain) chaseRecall(now time.Time) (scroll bool, ok bool) {
	v := &b.lead
	if !b.playerLed() || !v.teleported || v.seen || v.home || v.broke || b.partyTrip() ||
		now.Sub(v.lost) < leaderRecallDelay || b.inTown(now) {
		return false, false
	}
	// The scroll lands at the restart point of the region the member stands in
	// (restartpoint.Resolver.Town), so it is read to follow only when that town is
	// the one its leader landed in; otherwise /unstuck, the way with no scroll, takes
	// it to its own town, whence the leader's town is a gatekeeper trip away
	// (tripToLeaderTown) (#1225).
	town, ok := b.townOf(v.landing)
	if !ok {
		return false, false
	}
	own := b.escapeTown(b.world.Self.Position(now))
	if _, has := b.world.Inventory.ByTemplate(scrollOfEscape); has && own != nil && *own == town && b.safeToEscape(now) {
		return true, true
	}
	return false, !v.refused && !b.escape.open(now)
}

// recallAfterLeader is the next step of a member's recall after its
// leader (chaseRecall) by Scroll of Escape: it stands up, waits out a cast
// or a stand-up (the server queues an item cast behind them,
// item_skill_cast.go itemAICastBusy), reads the scroll once, and holds
// while the recall casts and escapeRetry after it (escapeWait), when it
// reads it again. One UseItem per escapeRetry; the item's own gate
// (network/item_use_gate.go) is the server's.
func (b *Brain) recallAfterLeader(now time.Time) Action {
	v, s := &b.lead, &b.world.Self
	switch {
	case !v.scrollAt.IsZero() && (s.Casting(now) || now.Sub(escapeWait(v.scrollAt, s.castEnd)) < escapeRetry):
		return Action{}
	case s.Sitting:
		return b.toggle(now)
	case s.Casting(now) || now.Sub(b.store.stoodAt) < storeStandSettle:
		return Action{}
	}
	it, _ := b.world.Inventory.ByTemplate(scrollOfEscape)
	return useItemAction(it)
}

// leaderReported reports whether a member of a player's party, its leader
// teleported away, knows where the leader is since: a PartyMemberPosition
// after the loss. Rule "follow" walks it there (or rule "travel" takes it
// by gatekeeper, tripToLeaderTown); a member short of its leader's fee
// (leaderWatch.broke) waits out the loss instead.
func (b *Brain) leaderReported() bool {
	v := &b.lead
	if !b.playerLed() || !v.teleported || v.broke {
		return false
	}
	m := b.world.Party.Members[v.id]
	return m != nil && m.PosAt.After(v.lost)
}
