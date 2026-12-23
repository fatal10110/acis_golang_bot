package party

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// lead is a lead bot's invitations and oustings, its join queue and a join
// bot's handover, owned by the brain's goroutine (rule "party"; the present
// partyLead).
type lead struct {
	// invitee is the member the invitation in flight went to, at sentAt; "" for
	// none. JoinParty names no one, so the bot remembers it. player marks an
	// invitee taken off the join queue.
	invitee string
	sentAt  time.Time
	player  bool
	// queue are the players who whispered join, in order (HeardJoin), and heard
	// when each sender may be answered again, by name.
	queue []string
	heard kit.Holds[string]
	// next is when the next invitation may go after a 164.
	next time.Time
	// retry is when each member may be invited again, by name.
	retry kit.Holds[string]
	// ousted are the members expelled whose window has not dropped them.
	ousted   map[string]bool
	handover handover
}

// handover is a join bot's handing of the party it was made leader of to a
// player (docs/parties/leader.md, "Handover"). start is zero while none runs;
// asked is the object id last asked, at at; left marks the withdrawal that ends
// it.
type handover struct {
	start time.Time
	asked int32
	at    time.Time
	left  bool
}

// waitFor keeps name from the next invitation for d after now. It drops the
// waits that ended by now, so a bot that never leads keeps the map to the
// members of its recent parties.
func (v *lead) waitFor(name string, now time.Time, d time.Duration) {
	if name == "" {
		return
	}
	v.retry.Prune(now)
	v.retry.Extend(name, now.Add(d))
}

// endInvite ends the invitation in flight: a listed member waits d for its next
// one, a join player already off the queue gets none.
func (v *lead) endInvite(now time.Time, d time.Duration) {
	if !v.player {
		v.waitFor(v.invitee, now, d)
	}
	v.invitee, v.player = "", false
}

// dropJoins forgets the join queue of a lead slot just cleared, so a later lead
// slot never invites a player who asked to join another party (plan section 6:
// never unasked). A player's invitation in flight still ends on its answer, but
// a 164 no longer puts it back on the queue.
func (v *lead) dropJoins() {
	v.queue, v.player = nil, false
}

// LeadEvent ends the invitation in flight on its answer or refusal and notes the
// members who left (the kernel's handler "partyLead"). It runs before the world
// applies ev: a dispersal (PartySmallWindowDeleteAll) counts every member of the
// party before it as left. Off: nothing.
func (p *Party) LeadEvent(ev botclient.Event, now time.Time) {
	if !p.active() {
		return
	}
	v, pol := &p.lead, p.p.Lead.WithDefaults()
	switch e := ev.(type) {
	case botclient.JoinParty:
		if v.invitee == "" {
			return
		}
		if e.Response == 1 {
			// The window adding it follows the answer; a lost add frees it for
			// another invitation one InviteWait later.
			v.endInvite(now, pol.InviteWait)
		} else {
			v.endInvite(now, pol.InviteRetry)
		}
	case botclient.SystemMessage:
		switch {
		case e.ID == botclient.MsgLeftParty:
			// A withdrawal or a disconnect (party/party.go remove).
			v.waitFor(e.Text[0], now, pol.InviteRetry)
		case v.invitee == "":
		case e.ID == botclient.MsgWaitingForReply:
			// The bot's own window: a join player goes back to the head.
			if v.player {
				v.queue = slices.Insert(v.queue, 0, v.invitee)
			}
			v.invitee, v.player, v.next = "", false, now.Add(pol.InviteWait)
		case inviteRefused(e, v.invitee):
			v.endInvite(now, pol.InviteRetry)
		}
	case botclient.PartySmallWindowDeleteAll:
		for _, m := range p.w.Party.Members {
			v.waitFor(m.Name, now, pol.InviteRetry)
		}
		v.ousted = nil
	case botclient.PartySmallWindowDelete:
		delete(v.ousted, e.Name)
	}
}

// inviteRefused reports whether m refuses the invitation to invitee: a refusal
// naming no one, one naming the invitee, or the 1987 text of a detached or
// jailed invitee.
func inviteRefused(m botclient.SystemMessage, invitee string) bool {
	switch m.ID {
	case botclient.MsgWrongTarget, botclient.MsgOnlyLeaderInvites, botclient.MsgPartyFull, botclient.MsgNoSuchInvitee:
		return m.Text[0] == ""
	case botclient.MsgS1IsBusyTryLater, botclient.MsgAlreadyInParty, botclient.MsgIgnoredBy, botclient.MsgBlockedEverything:
		return m.Text[0] == invitee
	case botclient.MsgS1:
		return m.Text[0] == botclient.InviteDetachedText || m.Text[0] == botclient.InviteJailedText
	}
	return false
}

// Rule is rule "party": it sends a lead bot's invitations and oustings and runs a
// join bot's handover (docs/parties/leader.md). It claims the decision only for a
// packet it sends. Off: no match.
//
// Pacing: one RequestJoinParty in flight (InviteWait, or the answer), one
// RequestOustPartyMember per decision, one RequestChangePartyLeader per
// HandoverWait for at most HandoverFor, the withdrawal through the orders'
// withdraw step; all under the frame bucket (Deps.Allow). The server gates none
// of them beyond the frame flood limits (gameserver/network/client_dispatch.go:188, 193 and 366).
func (p *Party) Rule(now time.Time) (Action, bool) {
	if !p.active() {
		return Action{}, false
	}
	slot := p.slot()
	leading := view.Leading(p.w)
	if slot.Kind != botclient.CommandJoin || !leading {
		p.lead.handover = handover{}
	}
	switch slot.Kind {
	case botclient.CommandLead:
		if a, ok := p.oust(slot, now); ok {
			return a, true
		}
		return p.invite(slot, now)
	case botclient.CommandJoin:
		if leading {
			return p.handOver(slot, now)
		}
	}
	return Action{}, false
}

// invite sends the next invitation of a lead bot in no party or leading its own
// (inside another party the server answers 154): one at a time, to nextInvitee,
// under the slot's loot rule (Command.Loot). An invitation with no answer within
// InviteWait ends and its invitee waits InviteRetry.
func (p *Party) invite(slot Command, now time.Time) (Action, bool) {
	pt, v := &p.w.Party, &p.lead
	if pt.In() && !view.Leading(p.w) {
		return Action{}, false
	}
	pol := p.p.Lead.WithDefaults()
	if v.invitee != "" {
		if now.Before(v.sentAt.Add(pol.InviteWait)) {
			return Action{}, false
		}
		// No answer: a silent client, or the Olympiad's silence (network/party.go).
		v.endInvite(now, pol.InviteRetry)
	}
	if now.Before(v.next) || len(pt.Members)+1 >= botclient.MaxPartyMembers {
		return Action{}, false
	}
	name, player := p.nextInvitee(slot, now)
	if name == "" {
		return Action{}, false
	}
	a := inviteAction(name, slot.Loot())
	if !p.permits(a, now) {
		return Action{}, false
	}
	if player {
		v.queue = v.queue[1:]
	}
	v.invitee, v.sentAt, v.player = name, now, player
	return a, true
}

// nextInvitee is who the next invitation goes to: the head of the join queue
// (player true) while the party has a free place (freePlaces), else the first
// member slot lists who is not the bot, not in the party and not waiting out an
// InviteRetry; "" for none. A queued player found in the party leaves the queue.
func (p *Party) nextInvitee(slot Command, now time.Time) (name string, player bool) {
	v := &p.lead
	v.queue = slices.DeleteFunc(v.queue, p.partyNamed)
	if len(v.queue) > 0 && p.freePlaces(slot) > 0 {
		return v.queue[0], true
	}
	for _, name := range strings.Fields(slot.Arg) {
		if name == p.w.Self.Name || p.partyNamed(name) || v.retry.Held(name, now) {
			continue
		}
		return name, false
	}
	return "", false
}

// freePlaces is how many places of the party a lead bot leads, or is about to,
// are free for join players: MaxPartyMembers less the members, the bot among
// them, less every bot slot lists not in the party (reconnecting, in the join
// hold, between invitations), whose places stay theirs. The server answers an
// invitation into a full party 155 (party/party.go BeginInvite).
func (p *Party) freePlaces(slot Command) int {
	n := botclient.MaxPartyMembers - 1 - len(p.w.Party.Members)
	for _, name := range strings.Fields(slot.Arg) {
		if name != p.w.Self.Name && !p.partyNamed(name) {
			n--
		}
	}
	return n
}

// partyNamed reports whether a member of the bot's party is named name.
func (p *Party) partyNamed(name string) bool { return view.PartyMateNamed(p.w, name) }

// oust expels from the party the bot leads one member a lead of this run listed
// and slot no longer does: a bot, never a player nobody listed.
func (p *Party) oust(slot Command, now time.Time) (Action, bool) {
	l, v := p.cfg.Link(), &p.lead
	if l == nil || !view.Leading(p.w) || len(l.Listed()) == 0 {
		return Action{}, false
	}
	listed := l.Listed()
	for _, id := range slices.Sorted(maps.Keys(p.w.Party.Members)) {
		name := p.w.Party.Members[id].Name
		if name == "" || !listed[name] || slotNames(slot, name) || v.ousted[name] {
			continue
		}
		a := oustAction(name)
		if !p.permits(a, now) {
			return Action{}, false
		}
		if v.ousted == nil {
			v.ousted = make(map[string]bool)
		}
		v.ousted[name] = true
		return a, true
	}
	return Action{}, false
}

// handOver runs the handover of a join bot made leader: with every other member
// a bot its slot names it withdraws at once, dispersing the party; else it hands
// the party to its players by object id, the lowest first, one each HandoverWait
// and back to the lowest after the last, and withdraws past HandoverFor or once
// no player is left. The join hold keeps it where it stands meanwhile (death's
// join hold). The withdrawal is the orders' rule "command" run at once, as the
// present ruleCommand: with orders off it is never sent.
func (p *Party) handOver(slot Command, now time.Time) (Action, bool) {
	v, pol := &p.lead.handover, p.p.Lead.WithDefaults()
	if v.start.IsZero() {
		v.start = now
	}
	if v.left {
		return Action{}, false
	}
	players := p.partyPlayers(slot)
	if len(players) == 0 || now.Sub(v.start) >= pol.HandoverFor {
		v.left = true
		p.orders.Withdraw()
		return p.orders.Rule(now)
	}
	if !v.at.IsZero() && now.Before(v.at.Add(pol.HandoverWait)) {
		return Action{}, false
	}
	id := players[0]
	if i := slices.IndexFunc(players, func(id2 int32) bool { return id2 > v.asked }); i >= 0 {
		id = players[i]
	}
	a := changeLeaderAction(p.w.Party.Members[id].Name)
	if !p.permits(a, now) {
		return Action{}, false
	}
	v.asked, v.at = id, now
	return a, true
}

// partyPlayers are the object ids, in order, of the members of the bot's party
// slot does not name: players.
func (p *Party) partyPlayers(slot Command) []int32 {
	var ids []int32
	for id, m := range p.w.Party.Members {
		if !slotNames(slot, m.Name) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// frame is an action of kind with payload.
func frame(kind botclient.ActionKind, payload []byte) Action {
	var a Action
	a.SetKind(kind)
	a.SetPayload(payload)
	return a
}

// inviteAction invites the player named name under loot rule loot.
func inviteAction(name string, loot int32) Action {
	return frame(botclient.ActInviteParty, botwire.EncodeRequestJoinParty(name, loot))
}

// oustAction expels the member named name.
func oustAction(name string) Action {
	return frame(botclient.ActOustParty, botwire.EncodeRequestOustPartyMember(name))
}

// changeLeaderAction hands the party to the member named name.
func changeLeaderAction(name string) Action {
	return frame(botclient.ActChangeLeader, botwire.EncodeRequestChangePartyLeader(name))
}
