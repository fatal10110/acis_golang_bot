package partyrooms

import (
	"math/rand/v2"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Action is botclient's, as in the other packages.
type Action = botclient.Action

// Hooks are what the rooms read from features above them (docs/new-brain.md
// section 5, the upward pairs of partyrooms). Each is a fact of the feature that
// owns it, set by that feature's wire and read when it is called, not when the
// rooms are wired. A nil one is that feature off, and its comment gives the
// answer then.
type Hooks struct {
	// StoreOpen reports whether a private store session is opening or open (the
	// store's active): false. A store left open by an earlier session still counts,
	// whatever this hook says (Self.StoreType).
	StoreOpen func() bool
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg is the brain's configuration: the claim table, the markers, the authority
	// and the party slot.
	Cfg *botclient.BrainConfig
	// Party says whether the bot is stranded and whether it left a leader's party as
	// stranding it; nil is party off, neither.
	Party *party.Party
	// Errand is the kernel's errand fact (a trainer, shop, class, dye or Newbie
	// Guide visit, a gatekeeper or supply trip, a valuables round, the arena trip
	// are in it as their features land): the bot volunteers for no room while one is
	// under way. Nil: none is.
	Errand func() facts.Errand
	// Rand draws the time to the next list; nil draws the shortest.
	Rand *rand.Rand
	// Ask is the cell the party claims read the leader of the room join asked from
	// (partyclaim's Ask): the claim the bot holds for that leader does not lapse with the
	// party invitation's 15 s while the room join waits its own invitation. Nil: none.
	Ask *facts.RoomAsk
}

// roomAnswer is the bot's answer to the room invitation that came at at from
// requester.
type roomAnswer struct {
	at        time.Time
	requester string
	accept    bool
}

// roomAsk is a room join the bot sent.
type roomAsk struct {
	room   int32
	leader string
	at     time.Time
}

// Rooms is the party rooms of one bot: its part in the party-matching rooms
// (rule "rooms"). The brain's goroutine owns it.
type Rooms struct {
	w     *botclient.World
	p     *botclient.Persona
	cfg   *botclient.BrainConfig
	party *party.Party
	// errand is the kernel's errand fact; nil is none under way.
	errand func() facts.Errand
	rng    *rand.Rand
	ask    *facts.RoomAsk
	hooks  Hooks

	// next is when the next list is due; zero until the bot first may volunteer.
	next time.Time
	// first is set while next is a random first draw no list has used: the bot found
	// out it is stranded after the draw lists at once (#1335).
	first bool
	// listedAt is when the list request in flight went out, zero for none; list is
	// its answer, got set once it came.
	listedAt time.Time
	list     []botclient.PartyRoom
	got      bool
	// waiting is set while the server holds the bot on its waiting list: from a list
	// request until the bot leaves it or enters a room.
	waiting bool
	// pick is the room the join the rule returned asks for; asked is the room the bot
	// asked to enter, and when, until the party invitation came or its wait ran out.
	pick  botclient.PartyRoom
	asked roomAsk
	// inRoom is the room the bot entered (PartyMatchDetail), 0 for none; roomLeader is
	// the leader of the room the bot asked to enter there, empty for a room it did not
	// ask.
	inRoom     int32
	roomLeader string
	// retry holds each leader the bot asked, until it may ask again.
	retry kit.Holds[string]
	// invite is the bot's answer to the open room invitation, once decided.
	invite roomAnswer
}

// New is the rooms of the bot in d.World.
func New(d Deps) *Rooms {
	return &Rooms{
		w: d.World, p: d.Persona, cfg: d.Cfg, party: d.Party, errand: d.Errand, rng: d.Rand, ask: d.Ask,
		retry: kit.Holds[string]{},
	}
}

// setAsked sets the room join asked and tells the party claims its leader.
func (r *Rooms) setAsked(a roomAsk) {
	r.asked = a
	if r.ask != nil {
		r.ask.Leader = a.leader
	}
}

// Hooks are the hooks of the value, which the features above set in their own
// wire calls; nil on a nil receiver, the feature off, where there is nothing to
// set.
func (r *Rooms) Hooks() *Hooks {
	if r == nil {
		return nil
	}
	return &r.hooks
}

// active reports whether r has what a decision needs: a world, a persona and the
// configuration.
func (r *Rooms) active() bool { return r != nil && r.w != nil && r.p != nil && r.cfg != nil }

// between is a random time in [lo, hi]: lo for a bot with no source of chance.
func (r *Rooms) between(lo, hi time.Duration) time.Duration {
	if r.rng == nil {
		return lo
	}
	return lo + time.Duration(r.rng.Int64N(int64(max(hi-lo, 0))+1))
}

// roomListAction asks for the rooms near the bot that its level fits.
func roomListAction() Action {
	return frame(botclient.ActRoomList, botwire.EncodeRequestListPartyWaiting(1, botclient.RoomsNearMe, botclient.RoomsLevelsMine))
}

// roomAnswerAction answers the open room invitation.
func roomAnswerAction(accept bool) Action {
	a := frame(botclient.ActRoomAnswer, botwire.EncodeAnswerJoinPartyRoom(accept))
	a.SetYes(accept)
	return a
}

// frame is an action of kind with payload.
func frame(kind botclient.ActionKind, payload []byte) Action {
	var a Action
	a.SetKind(kind)
	a.SetPayload(payload)
	return a
}

// Rule runs a partyless support bot's room volunteering (docs/parties/rooms.md,
// rule "rooms"): every RoomPolicy.ListEvery it lists the rooms near it, asks to
// enter the first one a player leads that has a place, fits its level, no other bot
// of the process claimed, and whose leader it did not ask within RoomPolicy.Retry,
// claiming the leader; then it waits RoomPolicy.Wait for the leader's party
// invitation, which rule "prompt" answers through the persona's JoinParty. It
// leaves the waiting list after every list that ends in no join, and a room whose
// invitation never came. The steps that leave run whatever the bot does; a list goes
// out only while the bot may volunteer.
//
// Pacing: one RequestListPartyWaiting per ListEvery (at least 30 s) per bot and per
// 500 ms per process (PartyClaims.ListTurn); one RequestJoinPartyRoom per list, and
// per leader per Retry (at least 2 minutes); one exit per list or refusal and one
// withdrawal per room. All under the frame bucket; the server gates none of them
// beyond the frame flood limits (network/client_dispatch.go). Off: no match.
func (r *Rooms) Rule(now time.Time) (Action, bool) {
	if !r.active() {
		return Action{}, false
	}
	pol := r.p.Rooms.WithDefaults()
	inParty := r.w.Party.In()
	if r.asked.leader != "" && (inParty || now.Sub(r.asked.at) >= pol.Wait) {
		if !inParty {
			r.giveUp(now, pol)
		}
		r.releaseJoin()
		r.setAsked(roomAsk{})
	}
	// An accepted room invitation waits for its answer (AnswerInvite).
	if r.asked.leader != "" || r.invite.accept && r.w.Prompts.Room.Pending(now) {
		return Action{}, false
	}
	// The bot leaves its room once it is in no party, or in one its room's leader does
	// not lead (it took another invitation): the server takes it out only when it
	// leaves the party (partymatch LeaveWithParty).
	if r.inRoom != 0 && (!inParty || r.roomLeader != "" && r.ledByOther(r.roomLeader)) {
		return frame(botclient.ActRoomWithdraw, botwire.EncodeRequestWithdrawPartyRoom(r.inRoom)), true
	}
	if !r.listedAt.IsZero() && (r.got || now.Sub(r.listedAt) >= botclient.RoomListAnswer) {
		if !r.mayVolunteer(now) {
			r.pick = botclient.PartyRoom{}
		} else if room, ok := r.pickRoom(now); ok {
			r.pick = room
			return frame(botclient.ActRoomJoin, botwire.EncodeRequestJoinPartyRoom(room.ID, botclient.RoomsNearMe, botclient.RoomsLevelsMine)), true
		}
		r.pick, r.listedAt, r.list, r.got = botclient.PartyRoom{}, time.Time{}, nil, false
		r.releaseJoin()
	}
	if !r.listedAt.IsZero() {
		return Action{}, false
	}
	if r.waiting {
		return frame(botclient.ActRoomExit, botwire.EncodeRequestExitPartyMatchingWaitingRoom()), true
	}
	if !r.mayVolunteer(now) {
		return Action{}, false
	}
	if r.next.IsZero() {
		// A stranded bot (#946) lists at once: the rooms are its way out.
		r.next = now
		if !r.party.Stranded() {
			r.next = now.Add(r.between(0, pol.ListEvery))
			r.first = true
		}
	}
	// The spot rule runs after this one, so the bot found out it is stranded only after
	// it drew its first list: that draw gives way, once.
	if r.first && r.party.Stranded() {
		r.next, r.first = now, false
	}
	if now.Before(r.next) || !r.cfg.PartyClaims.ListTurn(now) {
		return Action{}, false
	}
	return roomListAction(), true
}

// ledByOther reports whether the bot's party has a leader of a known name other
// than leader.
func (r *Rooms) ledByOther(leader string) bool {
	p, self := &r.w.Party, &r.w.Self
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

// mayVolunteer reports whether the bot may list rooms and ask to enter one at now:
// its persona volunteers (RoomPolicy.Join, RoleSupport or the bot stranded, #946, a
// JoinParty hook) in a process with a claim table; it is alive, out of combat, in no
// party, holds no party slot or claim, has no invitation open, and runs no errand or
// trip.
func (r *Rooms) mayVolunteer(now time.Time) bool {
	c, p, w := r.cfg.PartyClaims, r.p, r.w
	if c == nil || !p.Rooms.Join || p.Role != botclient.RoleSupport && !r.party.Stranded() || p.JoinParty == nil {
		return false
	}
	if w.Self.Dead || w.Self.InCombat || w.Party.In() || view.Slotted(view.Slot(r.cfg)) || w.Prompts.Party.Pending(now) {
		return false
	}
	// A claim of the bot's own room join is no other party's.
	if leader, _, ok := c.HeldBy(w.Self.ObjectID); ok && leader != r.pick.Leader && leader != r.asked.leader {
		return false
	}
	return !r.onErrand()
}

// onErrand reports whether an errand or a trip runs: one the kernel's errand fact
// holds (a trainer, shop, class, dye or Newbie Guide visit, a gatekeeper or supply
// trip, an arena trip, a valuables round, the warehouse, gear, enchant), or a store
// (the present errandRunning's).
func (r *Rooms) onErrand() bool {
	return r.errand != nil && r.errand().Active || r.storeOpen() || r.w.Self.StoreType != 0
}

// storeOpen is the store's active, false without the store.
func (r *Rooms) storeOpen() bool { return r.hooks.StoreOpen != nil && r.hooks.StoreOpen() }

// pickRoom returns the first room of the list in flight the bot may ask to enter at
// now, claiming its leader for the bot: it has a place, the bot's level fits its
// range and its leader waits for no retry, nor leads a party the bot left as
// stranding it (StrandLeft, #933); a GM the bot knows (Authority.KnowsName) leads it
// and fewer bots of the process asked to enter it than it has free places
// (PartyClaims.ClaimRoom), or a player leads it (no name with the bot marker, so no
// bot party) and no other bot of the process holds the player.
func (r *Rooms) pickRoom(now time.Time) (botclient.PartyRoom, bool) {
	self, c := &r.w.Self, r.cfg.PartyClaims
	if c == nil {
		return botclient.PartyRoom{}, false
	}
	for _, room := range r.list {
		if room.Leader == "" || strings.EqualFold(room.Leader, self.Name) ||
			room.Members >= room.MaxMembers || self.Level < room.MinLevel || self.Level > room.MaxLevel ||
			r.retry.Held(room.Leader, now) || r.party.StrandLeft(room.Leader, now) {
			continue
		}
		if r.knownGM(room.Leader, now) {
			if c.ClaimRoom(room.Leader, self.ObjectID, room.MaxMembers-room.Members) {
				return room, true
			}
			continue
		}
		if !r.cfg.Markers().Marks(room.Leader) && c.Claim(room.Leader, self.ObjectID, now) {
			return room, true
		}
	}
	return botclient.PartyRoom{}, false
}

// knownGM reports whether name is a GM the bot knows at now: a commander or a GM a
// database check confirmed, in sight or a known sender (Authority.KnowsName). A GM
// out of sight who never whispered the bot looks like a player.
func (r *Rooms) knownGM(name string, now time.Time) bool {
	a := r.cfg.Authority
	return a != nil && a.KnowsName(r.w, name, now)
}

// releaseJoin gives back the bot's place among the bots asking to enter a GM's room
// (PartyClaims.ClaimRoom), if any.
func (r *Rooms) releaseJoin() {
	if c := r.cfg.PartyClaims; c != nil {
		c.ReleaseRoom(r.w.Self.ObjectID)
	}
}

// AnswerInvite answers the open room invitation (it is rule "prompt"'s, through the
// prompts' SetRoom, so no fight holds it past its lapse): it accepts one whose
// requester the persona's JoinParty accepts (a GM the bot knows passes through
// Authority.Hooks; a player is claimed for the bot, as its party invitation would be)
// while the bot may volunteer and has no room join of its own (mayAnswer), and
// declines every other. The server enters an accepting bot into the room only while it
// is on the waiting list (partymatch JoinNotWaiting), so a bot off it lists the rooms
// first, taking a list turn (PartyClaims.ListTurn); with no turn within
// botclient.RoomInviteLast it declines, so the invitation never lapses. An accepted
// invitation waits RoomPolicy.Wait for the leader's party invitation, as a room join
// does (Rule). It reports whether an invitation was pending, and the action to send
// (none while it waits for a list turn).
//
// Pacing: per invitation at most one RequestListPartyWaiting, within 500 ms per
// process, and one AnswerJoinPartyRoom, under the frame bucket; the server gates
// neither beyond the frame flood limits (network/client_dispatch.go). Off: no match.
func (r *Rooms) AnswerInvite(now time.Time) (Action, bool) {
	if !r.active() {
		return Action{}, false
	}
	inv := r.w.Prompts.Room
	if !inv.Pending(now) {
		return Action{}, false
	}
	if !r.invite.at.Equal(inv.At) || r.invite.requester != inv.Requester {
		r.invite = roomAnswer{at: inv.At, requester: inv.Requester, accept: r.mayAnswer(inv.Requester, now)}
	}
	switch {
	case !r.invite.accept:
		return roomAnswerAction(false), true
	case r.waiting:
		return roomAnswerAction(true), true
	case now.Sub(inv.At) >= botclient.RoomInviteLast:
		// Checked before a list turn: a re-list this late would answer on the next tick,
		// after the invitation lapsed.
		r.invite.accept = false
		if c := r.cfg.PartyClaims; c != nil {
			if leader, _, ok := c.HeldBy(r.w.Self.ObjectID); ok && leader == inv.Requester {
				c.Release(r.w.Self.ObjectID)
			}
		}
		return roomAnswerAction(false), true
	case r.cfg.PartyClaims.ListTurn(now):
		// The list's answer is no rooms window the rule picks from: the invitation names
		// its room.
		return frame(botclient.ActRoomRelist, roomListAction().Payload()), true
	}
	return Action{}, false
}

// mayAnswer reports whether the bot accepts the room invitation of requester at now:
// it may volunteer (mayVolunteer), keeps no store (store mode runs no rule "rooms"),
// asked to enter no room and is in none, did not leave requester's party as stranding
// it (StrandLeft, #933), and the persona's JoinParty accepts requester.
func (r *Rooms) mayAnswer(requester string, now time.Time) bool {
	if !r.p.Has(botclient.FeaturePartyRooms) || requester == "" || strings.EqualFold(requester, r.w.Self.Name) ||
		r.storeOpen() || r.w.Self.StoreType != 0 ||
		r.asked.leader != "" || r.inRoom != 0 || r.party.StrandLeft(requester, now) || !r.mayVolunteer(now) {
		return false
	}
	return r.p.JoinParty(r.w, requester, now)
}

// giveUp ends the room join in flight with no party from it: its leader waits
// pol.Retry, the bot gives its claim on the leader back, and its next list waits a
// whole ListEvery from now.
func (r *Rooms) giveUp(now time.Time, pol botclient.RoomPolicy) {
	r.next, r.first = now.Add(r.between(pol.ListEvery, pol.ListEvery+pol.ListEvery/2)), false
	r.retry.Prune(now)
	r.retry.Set(r.asked.leader, now.Add(pol.Retry))
	if c := r.cfg.PartyClaims; c != nil {
		if leader, _, ok := c.HeldBy(r.w.Self.ObjectID); ok && leader == r.asked.leader {
			c.Release(r.w.Self.ObjectID)
		}
		c.ReleaseRoom(r.w.Self.ObjectID)
	}
}

// Event takes the answers to the bot's room requests: the list it asked, the room it
// entered or left, a refused join. It is the kernel's handler "room", after Apply.
// Off: nothing.
func (r *Rooms) Event(ev botclient.Event, now time.Time) {
	if !r.active() {
		return
	}
	switch e := ev.(type) {
	case botclient.PartyMatchList:
		if !r.listedAt.IsZero() && !r.got {
			r.list, r.got = e.Rooms, true
		}
	case botclient.PartyMatchDetail:
		// Entering a room takes the bot off the waiting list (partymatch join). A detail
		// of the room the bot is in revises its terms and keeps its leader. An accepted
		// invitation names no room (asked.room 0): the room it enters is its requester's.
		// A bot in a GM's room counts among its members, no longer among the bots asking
		// to enter it.
		switch {
		case r.asked.leader != "" && e.RoomID != r.inRoom && (r.asked.room == e.RoomID || r.asked.room == 0):
			r.roomLeader = r.asked.leader
			r.releaseJoin()
		case e.RoomID != r.inRoom:
			r.roomLeader = ""
		}
		r.inRoom, r.waiting = e.RoomID, false
	case botclient.ExClosePartyRoom:
		// Ousted, or the room disbanded: the server may have put the bot back on the
		// waiting list, which an exit leaves at no cost.
		r.inRoom, r.roomLeader, r.waiting = 0, "", true
	case botclient.SystemMessage:
		if e.ID == botclient.MsgCantEnterPartyRoom && r.asked.leader != "" {
			// A refused join leaves the bot on the waiting list.
			r.giveUp(now, r.p.Rooms.WithDefaults())
			r.setAsked(roomAsk{})
		}
	}
}

// Sent records a room request the brain sent at now. It is the kernel's sent hook
// "roomSent", for the kinds of the room requests. Off: nothing.
func (r *Rooms) Sent(a Action, now time.Time) {
	if !r.active() {
		return
	}
	pol := r.p.Rooms.WithDefaults()
	switch a.Kind() {
	case botclient.ActRoomList:
		r.listedAt, r.list, r.got, r.waiting = now, nil, false, true
		r.next, r.first = now.Add(r.between(pol.ListEvery, pol.ListEvery+pol.ListEvery/2)), false
	case botclient.ActRoomJoin:
		r.setAsked(roomAsk{room: r.pick.ID, leader: r.pick.Leader, at: now})
		r.pick, r.listedAt, r.list, r.got = botclient.PartyRoom{}, time.Time{}, nil, false
	case botclient.ActRoomExit:
		r.waiting = false
	case botclient.ActRoomWithdraw:
		r.inRoom, r.roomLeader = 0, ""
	case botclient.ActRoomRelist:
		// The list's answer is no rooms window the rule picks from: the invitation
		// names its room.
		r.waiting = true
	case botclient.ActRoomAnswer:
		// The server takes the invitation with the answer.
		if a.Yes() {
			r.setAsked(roomAsk{leader: r.w.Prompts.Room.Requester, at: now})
			r.pick, r.listedAt, r.list, r.got = botclient.PartyRoom{}, time.Time{}, nil, false
		}
		r.w.Prompts.Room, r.invite = botclient.RoomInvite{}, roomAnswer{}
	}
}
