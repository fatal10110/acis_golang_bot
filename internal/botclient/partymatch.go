package botclient

import (
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Party matching (Alt+L) as a partyless support bot uses it: it lists the
// rooms players opened near it, asks to enter one, and waits there for the
// leader's party invitation (docs/parties/rooms.md). Server paths are under
// internal/gameserver: network/partymatch.go, partymatch/partymatch.go.

// The window filters a list request and a room join name (partymatch
// NearMe, LevelsMine): the rooms whose leader stands in the asker's world
// region and whose level range holds the asker's level.
const (
	roomsNearMe     int32 = -2
	roomsLevelsMine int32 = 0
)

// The party-matching system messages the bot reads
// (serverpackets/partymatch.go).
const (
	// msgCantEnterPartyRoom refuses a room join: no such room, a full one,
	// or a level out of its range.
	msgCantEnterPartyRoom = 1413
)

// Room pacing. They are operational limits, not persona defaults (D6): no
// RoomPolicy lists or asks faster.
const (
	// roomListMin is the shortest RoomPolicy.ListEvery. The server limits
	// RequestListPartyWaiting by the frame flood gate alone
	// (network/client_dispatch.go registers it whenLive), so each bot's
	// cadence and roomListGap are the only bounds on the listing load.
	roomListMin = 30 * time.Second
	// roomListGap spaces the RequestListPartyWaiting of every bot of a
	// process (PartyClaims.listTurn): a swarm lists at most two rooms
	// windows a second, however many bots it runs.
	roomListGap = 500 * time.Millisecond
	// roomListAnswer is how long the bot waits for the PartyMatchList its
	// request asks before it leaves the waiting list without one.
	roomListAnswer = 5 * time.Second
	// roomRetryMin is the shortest RoomPolicy.Retry: one room join per bot
	// per leader within it.
	roomRetryMin = 2 * time.Minute
	// roomInviteLast is how long after a room invitation came a bot that
	// accepts it still waits for a list turn to get back on the waiting
	// list; then it declines. The invitation lapses after
	// partyInviteTimeout, holding the bot's one request slot the leader's
	// party invitation needs, so the bot never lets it lapse.
	roomInviteLast = 10 * time.Second
)

// RoomPolicy is how a partyless support bot volunteers for the
// party-matching rooms players open (rule "rooms", docs/parties/rooms.md).
// Persona defaults (D6); roomListMin and roomRetryMin floor the timings.
type RoomPolicy struct {
	// Join enables the rule. Only a RoleSupport persona with a JoinParty
	// hook in a process with a claim table volunteers.
	Join bool
	// ListEvery is the time between two room lists of the bot, plus a
	// random part of up to half of it; the first list comes a random part
	// of it after the bot may first volunteer, at once for a stranded bot
	// (#946).
	ListEvery time.Duration
	// Wait is how long the bot waits for the leader's party invitation
	// after it asked to enter the room; then it leaves the room.
	Wait time.Duration
	// Retry is how long a leader whose room the bot asked to enter, or
	// which refused it, waits before the bot asks its room again.
	Retry time.Duration
}

// defaultRoomPolicy is DefaultPersona's.
func defaultRoomPolicy() RoomPolicy {
	return RoomPolicy{Join: true, ListEvery: 2 * time.Minute, Wait: 2 * time.Minute, Retry: 15 * time.Minute}
}

// WithDefaults is p with each timing not above zero the default's, and
// none below its floor.
func (p RoomPolicy) WithDefaults() RoomPolicy {
	d := defaultRoomPolicy()
	return RoomPolicy{
		Join:      p.Join,
		ListEvery: max(positiveOr(p.ListEvery, d.ListEvery), roomListMin),
		Wait:      positiveOr(p.Wait, d.Wait),
		Retry:     max(positiveOr(p.Retry, d.Retry), roomRetryMin),
	}
}

// roomVolunteer is the bot's part in the party-matching rooms (rule
// "rooms"). It is owned by the brain goroutine.
type roomVolunteer struct {
	// next is when the next list is due; zero until the bot first may
	// volunteer.
	next time.Time
	// first is set while next is a random first draw no list has used: the
	// bot found out it is stranded after the draw lists at once (#1335).
	first bool
	// listedAt is when the list request in flight went out, zero for none;
	// list is its answer, got set once it came.
	listedAt time.Time
	list     []PartyRoom
	got      bool
	// waiting is set while the server holds the bot on its waiting list:
	// from a list request until the bot leaves it or enters a room.
	waiting bool
	// pick is the room the join the rule returned asks for; asked is the
	// room the bot asked to enter, and when, until the party invitation
	// came or its wait ran out.
	pick  PartyRoom
	asked roomAsk
	// inRoom is the room the bot entered (PartyMatchDetail), 0 for none;
	// roomLeader is the leader of the room the bot asked to enter there,
	// empty for a room it did not ask.
	inRoom     int32
	roomLeader string
	// retry holds each leader the bot asked, until it may ask again.
	retry holds[string]
	// invite is the bot's answer to the open room invitation, once
	// decided.
	invite roomAnswer
}

// roomAnswer is the bot's answer to the room invitation that came at at
// from requester.
type roomAnswer struct {
	at        time.Time
	requester string
	accept    bool
}

// RoomInvite is a party-matching room invitation waiting for the bot's
// answer (ExAskJoinPartyRoom).
type RoomInvite struct {
	Open      bool
	Requester string
	// At is when the invitation arrived.
	At time.Time
}

// Pending reports whether the invitation is open and still answerable at
// now: the server keeps it as long as a party invitation
// (request.RequestTimeout).
func (p RoomInvite) Pending(now time.Time) bool {
	return p.Open && now.Sub(p.At) < PartyInviteTimeout
}

// roomAsk is a room join the bot sent.
type roomAsk struct {
	room   int32
	leader string
	at     time.Time
}

// roomListAction asks for the rooms near the bot that its level fits.
func roomListAction() Action {
	return Action{kind: ActRoomList, payload: botwire.EncodeRequestListPartyWaiting(1, roomsNearMe, roomsLevelsMine)}
}

// ruleRooms runs a partyless support bot's room volunteering
// (docs/parties/rooms.md): every RoomPolicy.ListEvery it lists the rooms
// near it, asks to enter the first one a player leads that has a place,
// fits its level, no other bot of the process claimed, and whose leader it
// did not ask within RoomPolicy.Retry, claiming the leader; then it waits
// RoomPolicy.Wait for the leader's party invitation, which rule "prompt"
// answers through the persona's JoinParty. It leaves the waiting list
// after every list that ends in no join, and a room whose invitation never
// came. The steps that leave run whatever the bot does; a list goes out
// only while the bot may volunteer.
//
// Pacing: one RequestListPartyWaiting per ListEvery (at least roomListMin)
// per bot and per roomListGap per process (PartyClaims.listTurn); one
// RequestJoinPartyRoom per list, and per leader per Retry (at least
// roomRetryMin); one exit per list or refusal and one withdrawal per room.
// All under the frame bucket; the server gates none of them beyond the
// frame flood limits (network/client_dispatch.go).
func (b *Brain) ruleRooms(now time.Time) (Action, bool) {
	v, pol := &b.rooms, b.persona.Rooms.WithDefaults()
	inParty := b.world.Party.In()
	if v.asked.leader != "" && (inParty || now.Sub(v.asked.at) >= pol.Wait) {
		if !inParty {
			b.roomGiveUp(now, pol)
		}
		b.releaseRoomJoin()
		v.asked = roomAsk{}
	}
	// An accepted room invitation waits for its answer (answerRoomInvite).
	if v.asked.leader != "" || v.invite.accept && b.world.Prompts.Room.Pending(now) {
		return Action{}, false
	}
	// The bot leaves its room once it is in no party, or in one its room's
	// leader does not lead (it took another invitation): the server takes
	// it out only when it leaves the party (partymatch LeaveWithParty).
	if v.inRoom != 0 && (!inParty || v.roomLeader != "" && b.ledByOther(v.roomLeader)) {
		return Action{kind: ActRoomWithdraw, payload: botwire.EncodeRequestWithdrawPartyRoom(v.inRoom)}, true
	}
	if !v.listedAt.IsZero() && (v.got || now.Sub(v.listedAt) >= roomListAnswer) {
		if !b.mayVolunteer(now) {
			v.pick = PartyRoom{}
		} else if r, ok := b.pickRoom(now); ok {
			v.pick = r
			return Action{kind: ActRoomJoin, payload: botwire.EncodeRequestJoinPartyRoom(r.ID, roomsNearMe, roomsLevelsMine)}, true
		}
		v.pick, v.listedAt, v.list, v.got = PartyRoom{}, time.Time{}, nil, false
		b.releaseRoomJoin()
	}
	if !v.listedAt.IsZero() {
		return Action{}, false
	}
	if v.waiting {
		return Action{kind: ActRoomExit, payload: botwire.EncodeRequestExitPartyMatchingWaitingRoom()}, true
	}
	if !b.mayVolunteer(now) {
		return Action{}, false
	}
	if v.next.IsZero() {
		// A stranded bot (#946) lists at once: the rooms are its way out.
		v.next = now
		if !b.stranded() {
			v.next = now.Add(b.between(0, pol.ListEvery))
			v.first = true
		}
	}
	// The spot rule runs after this one, so the bot found out it is stranded
	// only after it drew its first list: that draw gives way, once.
	if v.first && b.stranded() {
		v.next, v.first = now, false
	}
	if now.Before(v.next) || !b.cfg.PartyClaims.ListTurn(now) {
		return Action{}, false
	}
	return roomListAction(), true
}

// ledByOther reports whether the bot's party has a leader of a known name
// other than leader.
func (b *Brain) ledByOther(leader string) bool {
	p, self := &b.world.Party, &b.world.Self
	name := self.Name
	if p.LeaderID != self.ObjectID {
		m := p.Members[p.LeaderID]
		if m == nil || m.Name == "" {
			return false
		}
		name = m.Name
	}
	return !strings.EqualFold(name, leader)
}

// mayVolunteer reports whether the bot may list rooms and ask to enter one
// at now: its persona volunteers (RoomPolicy.Join, RoleSupport or the bot
// stranded, #946, a JoinParty hook) in a process with a claim table; it is
// alive, out of combat, in no party, holds no party slot or claim, has no
// invitation open, and runs no errand or trip.
func (b *Brain) mayVolunteer(now time.Time) bool {
	c, p, w := b.cfg.PartyClaims, &b.persona, b.world
	if c == nil || !p.Rooms.Join || p.Role != RoleSupport && !b.stranded() || p.JoinParty == nil {
		return false
	}
	if w.Self.Dead || w.Self.InCombat || w.Party.In() || b.slotted() || w.Prompts.Party.Pending(now) {
		return false
	}
	// A claim of the bot's own room join is no other party's.
	if leader, _, ok := c.HeldBy(w.Self.ObjectID); ok && leader != b.rooms.pick.Leader && leader != b.rooms.asked.leader {
		return false
	}
	return !b.onErrand()
}

// onErrand reports whether an errand or a trip runs: one errandRunning
// covers, a trainer, shop, class, dye or Newbie Guide visit, a gatekeeper
// or supply trip, or a valuables round.
func (b *Brain) onErrand() bool {
	return b.errandRunning() || b.train.npc != 0 || b.shop.v.active() || b.class.v.active() ||
		b.dyes.v.active() || b.newbie.v.active() || b.trip.v.active() || b.supplyTrip.active() || b.pvp.arena.active() ||
		b.round.phase != roundIdle
}

// pickRoom returns the first room of the list in flight the bot may ask to
// enter at now, claiming its leader for the bot: it has a place, the bot's
// level fits its range and its leader waits for no retry, nor leads a
// party the bot left as stranding it (strandLeft, #933); a GM the bot
// knows (Authority.knowsName) leads it and fewer bots of the process asked
// to enter it than it has free places (PartyClaims.claimRoom), or a player
// leads it (no name with the bot marker, so no bot party) and no other bot
// of the process holds the player.
func (b *Brain) pickRoom(now time.Time) (PartyRoom, bool) {
	v, self, c := &b.rooms, &b.world.Self, b.cfg.PartyClaims
	if c == nil {
		return PartyRoom{}, false
	}
	for _, r := range v.list {
		if r.Leader == "" || strings.EqualFold(r.Leader, self.Name) ||
			r.Members >= r.MaxMembers || self.Level < r.MinLevel || self.Level > r.MaxLevel ||
			v.retry.held(r.Leader, now) || b.strandLeft(r.Leader, now) {
			continue
		}
		if b.knownGM(r.Leader, now) {
			if c.ClaimRoom(r.Leader, self.ObjectID, r.MaxMembers-r.Members) {
				return r, true
			}
			continue
		}
		if !b.cfg.markers.Marks(r.Leader) && c.Claim(r.Leader, self.ObjectID, now) {
			return r, true
		}
	}
	return PartyRoom{}, false
}

// knownGM reports whether name is a GM the bot knows at now: a commander or
// a GM a database check confirmed, in sight or a known sender
// (Authority.knowsName). A GM out of sight who never whispered the bot
// looks like a player.
func (b *Brain) knownGM(name string, now time.Time) bool {
	a := b.cfg.Authority
	return a != nil && a.KnowsName(b.world, name, now)
}

// releaseRoomJoin gives back the bot's place among the bots asking to
// enter a GM's room (PartyClaims.claimRoom), if any.
func (b *Brain) releaseRoomJoin() {
	if c := b.cfg.PartyClaims; c != nil {
		c.ReleaseRoom(b.world.Self.ObjectID)
	}
}

// answerRoomInvite answers the open room invitation (rule "prompt", so no
// fight holds it past its lapse): it accepts one whose requester the
// persona's JoinParty accepts (a GM the bot knows passes through
// Authority.Hooks; a player is claimed for the bot, as its party
// invitation would be) while the bot may volunteer and has no room join of
// its own (mayAnswerRoom), and declines every other. The server enters an
// accepting bot into the room only while it is on the waiting list
// (partymatch JoinNotWaiting), so a bot off it lists the rooms first,
// taking a list turn (PartyClaims.listTurn); with no turn within
// roomInviteLast it declines, so the invitation never lapses. An accepted
// invitation waits RoomPolicy.Wait for the leader's party invitation, as a
// room join does (ruleRooms).
//
// Pacing: per invitation at most one RequestListPartyWaiting, within
// roomListGap per process, and one AnswerJoinPartyRoom, under the frame
// bucket; the server gates neither beyond the frame flood limits
// (network/client_dispatch.go).
func (b *Brain) answerRoomInvite(now time.Time) (Action, bool) {
	inv, v := b.world.Prompts.Room, &b.rooms
	if !inv.Pending(now) {
		return Action{}, false
	}
	if !v.invite.at.Equal(inv.At) || v.invite.requester != inv.Requester {
		v.invite = roomAnswer{at: inv.At, requester: inv.Requester, accept: b.mayAnswerRoom(inv.Requester, now)}
	}
	switch {
	case !v.invite.accept:
		return roomAnswerAction(false), true
	case v.waiting:
		return roomAnswerAction(true), true
	case now.Sub(inv.At) >= roomInviteLast:
		// Checked before a list turn: a re-list this late would answer on
		// the next tick, after the invitation lapsed.
		v.invite.accept = false
		if c := b.cfg.PartyClaims; c != nil {
			if leader, _, ok := c.HeldBy(b.world.Self.ObjectID); ok && leader == inv.Requester {
				c.Release(b.world.Self.ObjectID)
			}
		}
		return roomAnswerAction(false), true
	case b.cfg.PartyClaims.ListTurn(now):
		return Action{kind: ActRoomRelist, payload: roomListAction().payload}, true
	}
	return Action{}, false
}

// mayAnswerRoom reports whether the bot accepts the room invitation of
// requester at now: it may volunteer (mayVolunteer), keeps no store (store
// mode runs no rule "rooms"), asked to enter no room and is in none,
// did not leave requester's party as stranding it (strandLeft, #933), and
// the persona's JoinParty accepts requester.
func (b *Brain) mayAnswerRoom(requester string, now time.Time) bool {
	v := &b.rooms
	if !b.persona.Has(FeaturePartyRooms) || requester == "" || strings.EqualFold(requester, b.world.Self.Name) || b.store.active() || b.world.Self.StoreType != 0 ||
		v.asked.leader != "" || v.inRoom != 0 || b.strandLeft(requester, now) || !b.mayVolunteer(now) {
		return false
	}
	return b.persona.JoinParty(b.world, requester, now)
}

// roomAnswerAction answers the open room invitation.
func roomAnswerAction(accept bool) Action {
	return Action{kind: ActRoomAnswer, payload: botwire.EncodeAnswerJoinPartyRoom(accept), yes: accept}
}

// roomGiveUp ends the room join in flight with no party from it: its
// leader waits pol.Retry, the bot gives its claim on the leader back, and
// its next list waits a whole ListEvery from now.
func (b *Brain) roomGiveUp(now time.Time, pol RoomPolicy) {
	v := &b.rooms
	v.next, v.first = b.nextRoomList(now, pol), false
	v.retry.prune(now)
	v.retry.set(v.asked.leader, now.Add(pol.Retry))
	if c := b.cfg.PartyClaims; c != nil {
		if leader, _, ok := c.HeldBy(b.world.Self.ObjectID); ok && leader == v.asked.leader {
			c.Release(b.world.Self.ObjectID)
		}
		c.ReleaseRoom(b.world.Self.ObjectID)
	}
}

// nextRoomList is when the list after one at now is due: ListEvery and a
// random part of up to half of it later.
func (b *Brain) nextRoomList(now time.Time, pol RoomPolicy) time.Time {
	return now.Add(b.between(pol.ListEvery, pol.ListEvery+pol.ListEvery/2))
}

// roomEvent takes the answers to the bot's room requests: the list it
// asked, the room it entered or left, a refused join.
func (b *Brain) roomEvent(ev Event, now time.Time) {
	v := &b.rooms
	switch e := ev.(type) {
	case PartyMatchList:
		if !v.listedAt.IsZero() && !v.got {
			v.list, v.got = e.Rooms, true
		}
	case PartyMatchDetail:
		// Entering a room takes the bot off the waiting list
		// (partymatch join). A detail of the room the bot is in revises its
		// terms and keeps its leader. An accepted invitation names no room
		// (asked.room 0): the room it enters is its requester's. A bot in a
		// GM's room counts among its members, no longer among the bots
		// asking to enter it.
		switch {
		case v.asked.leader != "" && e.RoomID != v.inRoom && (v.asked.room == e.RoomID || v.asked.room == 0):
			v.roomLeader = v.asked.leader
			b.releaseRoomJoin()
		case e.RoomID != v.inRoom:
			v.roomLeader = ""
		}
		v.inRoom, v.waiting = e.RoomID, false
	case ExClosePartyRoom:
		// Ousted, or the room disbanded: the server may have put the bot
		// back on the waiting list, which an exit leaves at no cost.
		v.inRoom, v.roomLeader, v.waiting = 0, "", true
	case SystemMessage:
		if e.ID == msgCantEnterPartyRoom && v.asked.leader != "" {
			// A refused join leaves the bot on the waiting list.
			b.roomGiveUp(now, b.persona.Rooms.WithDefaults())
			v.asked = roomAsk{}
		}
	}
}

// roomSent records a room request the brain sent at now.
func (b *Brain) roomSent(a Action, now time.Time) {
	v, pol := &b.rooms, b.persona.Rooms.WithDefaults()
	switch a.kind {
	case ActRoomList:
		v.listedAt, v.list, v.got, v.waiting = now, nil, false, true
		v.next, v.first = b.nextRoomList(now, pol), false
	case ActRoomJoin:
		v.asked = roomAsk{room: v.pick.ID, leader: v.pick.Leader, at: now}
		v.pick, v.listedAt, v.list, v.got = PartyRoom{}, time.Time{}, nil, false
	case ActRoomExit:
		v.waiting = false
	case ActRoomWithdraw:
		v.inRoom, v.roomLeader = 0, ""
	case ActRoomRelist:
		// The list's answer is no rooms window the rule picks from: the
		// invitation names its room.
		v.waiting = true
	case ActRoomAnswer:
		// The server takes the invitation with the answer.
		if a.yes {
			v.asked = roomAsk{leader: b.world.Prompts.Room.Requester, at: now}
			v.pick, v.listedAt, v.list, v.got = PartyRoom{}, time.Time{}, nil, false
		}
		b.world.Prompts.Room, v.invite = RoomInvite{}, roomAnswer{}
	}
}
