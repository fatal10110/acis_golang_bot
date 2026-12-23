package party

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// HeardJoin takes a player's join whispered at now to a bot holding a party slot
// (orders' Hooks.HeardJoin; D28, docs/parties/players.md): a lead bot queues the
// player for its party rule while a place is free (freePlaces, less the players
// queued or invited) and answers "party is full" otherwise; a join member answers
// "ask <leader>", naming its slot's leader. Each sender gets one answer per
// InviteRetry from when it is heard: a join sooner, from a queued player, the one
// invited or a member, gets nothing. No authority is asked: the whisper costs no
// database query. With no slot, or off: nothing.
func (p *Party) HeardJoin(t botclient.Tell, now time.Time) {
	if !p.active() {
		return
	}
	slot := p.slot()
	if !view.Slotted(slot) {
		return
	}
	v := &p.lead
	if v.heard.Held(t.Name(), now) || slices.Contains(v.queue, t.Name()) ||
		v.player && v.invitee == t.Name() || p.partyNamed(t.Name()) {
		return
	}
	pol := p.p.Lead.WithDefaults()
	v.heard.Prune(now)
	v.heard.Set(t.Name(), now.Add(pol.InviteRetry))
	if slot.Kind == botclient.CommandJoin {
		p.joinReply(t.Name(), botclient.ReplyJoinAskPrefix+slotLeader(slot), now)
		return
	}
	queued := len(v.queue)
	if v.player {
		queued++
	}
	if p.freePlaces(slot)-queued <= 0 {
		p.joinReply(t.Name(), botclient.ReplyJoinPartyFull, now)
		return
	}
	v.queue = append(v.queue, t.Name())
	p.reacts(now)
}

// joinReply whispers text back to the player named name who asked to join, through
// the orders' reply slot (rule "command", held only by the chat gate). None to a
// name with the bot marker, none while another reply waits, none past
// LeadPolicy.JoinReplies within the hour; the reply counts there and not in
// ChatPolicy.Total.
//
// Pacing: the chat gate through rule "command", and JoinReplies an hour (the
// ChatLog's own window). With orders off no reply is held, so none is sent.
func (p *Party) joinReply(name, text string, now time.Time) {
	if p.cfg.Markers().Marks(name) || p.orders.Replying() ||
		p.cfg.Chat() == nil || !p.cfg.Chat().JoinAllows(now, p.p.Lead.WithDefaults().JoinReplies) {
		return
	}
	p.orders.Reply(botclient.TellAction(name, botclient.ClipChat(text)))
	p.reacts(now)
}

// InviteMe obeys a player's invite me (orders' Hooks.InviteMe; D28): the authority
// refused the sender, or there is none. Only a Support member in its bot party
// (inSlotParty under a join) acts, and only when it claims the player first in the
// claim table (ClaimPending): it clears its slot, withdraws (rule "command") and
// whispers "invite me" back, but not to a name with the bot marker. Any other bot
// ignores it (D3), as does every bot of a process without a claim table. Off:
// nothing.
func (p *Party) InviteMe(t botclient.Tell, now time.Time) {
	if !p.active() {
		return
	}
	c, slot := p.cfg.PartyClaims, p.slot()
	if c == nil || slot.Kind != botclient.CommandJoin || p.p.Role != botclient.RoleSupport || !view.InBotParty(p.w, slot) {
		return
	}
	if !c.ClaimPending(t.Name(), p.w.Self.ObjectID, now) {
		return
	}
	p.ClearSlot()
	if !p.cfg.Markers().Marks(t.Name()) {
		p.orders.Reply(botclient.TellAction(t.Name(), botclient.InviteMeText))
	}
	p.reacts(now)
}

// handoverToPlayer is the step of a bot whose slot a party window cleared at now
// with no invitation answer of its own: the server, or a bot made leader, passed
// the leadership of its bot party to a player. It asks its party hook about the
// new leader as an invitation would (Persona.JoinParty: a known GM keeps every
// bot, the claim table one bot for anyone else) and stays when accepted; else it
// withdraws.
func (p *Party) handoverToPlayer(now time.Time) {
	pt := &p.w.Party
	m := pt.Members[pt.LeaderID]
	if m == nil {
		return
	}
	if join := p.p.JoinParty; join != nil && join(p.w, m.Name, now) {
		return
	}
	p.orders.Withdraw()
}
