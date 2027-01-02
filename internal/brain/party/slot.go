package party

import (
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Status.PartyLeft: a slot a clearing event cleared, or the join hold's
// JoinWait (death's join hold, through ClearJoin).
const (
	partyLeftLeft    = "left"
	partyLeftTimeout = "timeout"
)

// SetSlot makes c, a lead or a join, the Bot's party slot (orders' Hooks.SetSlot).
// The orders have already dropped their standing order, its stay, roam, follow and
// assist, keeping a reply or a withdrawal not sent yet (#1157, round 1 of #1410):
// SetSlot sets the slot and why it was last cleared (none), a join's leader, which
// is known for the rest of the run (SlotAnswer), the members a lead lists, which
// are known for the rest of the run too (oust), and reweighs the spot. It clears no
// order. Off, or with no link: nothing.
func (p *Party) SetSlot(c Command) {
	if !p.active() {
		return
	}
	l := p.cfg.Link()
	if l == nil {
		return
	}
	l.SetParty(c)
	l.SetPartyLeft("")
	defer p.spots.Reweigh()
	switch c.Kind {
	case botclient.CommandJoin:
		leaders := l.Leaders()
		if leaders == nil {
			leaders = make(map[string]bool)
			l.SetLeaders(leaders)
		}
		leaders[slotLeader(c)] = true
	case botclient.CommandLead:
		listed := l.Listed()
		if listed == nil {
			listed = make(map[string]bool)
			l.SetListed(listed)
		}
		for _, name := range strings.Fields(c.Arg) {
			listed[name] = true
		}
	}
}

// Unparty carries out the panel's unparty (orders' Hooks.Unparty): it clears the
// party slot and withdraws only from the bot party the slot named, never from a
// player's; the orders' rule "command" sends the withdrawal. A slot cleared in no
// party resets the leader watch, so a bot freed from a dispersed bot party neither
// whispers its old leader nor casts /unstuck (docs/parties/members.md, "Clearing
// from no party"). A join member out of range of its leader logs what it did
// meanwhile (logBehind). With no slot it does nothing.
func (p *Party) Unparty() {
	if !p.active() {
		return
	}
	l := p.cfg.Link()
	if l == nil {
		return
	}
	slot := l.Party()
	if slot.Kind == 0 {
		return
	}
	if slot.Kind == botclient.CommandJoin {
		p.logBehind()
	}
	l.SetParty(Command{})
	l.SetPartyLeft("")
	p.leaveSlot(slot)
}

// ClearSlot is the step of every slot clearing event (docs/parties/orders.md,
// "Slot clearing"; orders' Hooks.ClearSlot): a standing order of the panel or a
// GM, a leave, a GM's invite me, or the bot in a party its slot does not name. It
// clears the slot, records why (Status.PartyLeft "left") and leaves the slot's
// party as leaveSlot does, ahead of the order that follows. With no slot it does
// nothing and returns false.
func (p *Party) ClearSlot() bool {
	if !p.active() {
		return false
	}
	l := p.cfg.Link()
	if l == nil || l.Party().Kind == 0 {
		return false
	}
	slot := l.Party()
	l.SetParty(Command{})
	l.SetPartyLeft(partyLeftLeft)
	p.leaveSlot(slot)
	return true
}

// ClearJoin ends the join hold of slot (death's Hooks.ClearJoin): it clears the
// panel link's party slot, writes its "timeout" PartyLeft and gives the slot up
// (leaveSlot, which resets the leader watch for a bot in no party). Death logs
// the timeout.
func (p *Party) ClearJoin(slot Command) {
	if !p.active() {
		return
	}
	if l := p.cfg.Link(); l != nil {
		l.SetParty(Command{})
		l.SetPartyLeft(partyLeftTimeout)
	}
	p.leaveSlot(slot)
}

// leaveSlot ends the bot's part in the party slot just cleared: in the bot party
// slot named it withdraws (the orders' withdrawal, sent by rule "command" ahead of
// any reply); in no party it resets the leader watch, so a bot freed from a
// dispersed bot party neither whispers its old leader nor casts /unstuck. A join
// member the server made leader withdraws too, ending its handover
// (docs/parties/leader.md). In any other party it does nothing: it never takes a
// bot out of a player's party. A lead slot's join queue goes with it
// (lead.dropJoins): those players asked to join that party.
func (p *Party) leaveSlot(slot Command) {
	// A leader's spot weighs 1 at once, the spot kept.
	p.spots.Reweigh()
	if slot.Kind == botclient.CommandLead {
		p.lead.dropJoins()
	}
	switch {
	case !p.w.Party.In():
		p.death.ResetWatch()
	case view.InBotParty(p.w, slot), slot.Kind == botclient.CommandJoin && view.Leading(p.w):
		p.orders.Withdraw()
	}
}

// AnswerSent is the send hook of an answer to an invitation (the present
// Brain.sent, ActAnswerParty): the next party window of the bot's own is the one
// that answer led to. Any other frame: nothing.
func (p *Party) AnswerSent(a Action) {
	if p != nil && a.Kind() == botclient.ActAnswerParty {
		p.answered = true
	}
}

// SpotJoin gives back the spot the bot holds or farms beside when it joins a
// party it does not lead (the kernel's handler "spotJoin", after Apply;
// docs/parties/members.md, "Joining"): a member follows its leader, so a spot it
// kept would sit unused. wasIn is whether the bot was in a party before ev, which
// the entry reads before Apply. A leader change (the server's
// PartySmallWindowDeleteAll then PartySmallWindowAll) is a join too: the bot
// leading the party keeps its spot. Off: nothing.
func (p *Party) SpotJoin(ev botclient.Event, wasIn bool) {
	if !p.active() {
		return
	}
	if _, ok := ev.(botclient.PartySmallWindowAll); !ok || wasIn {
		return
	}
	if f := p.spots.Farm(); !f.Held && !f.Beside {
		return
	}
	if pt := &p.w.Party; pt.In() && pt.LeaderID != p.w.Self.ObjectID {
		p.spots.Leave()
	}
}

// SlotEvent applies the player-led-party rule on each party window at now (the
// kernel's handler "slotParty", after Apply): a bot in a party led by anyone its
// slot does not name (a player's or a GM's) clears its slot, players first (D28).
// A join member the server made leader keeps it for the handover
// (docs/parties/leader.md). A slot cleared on a window no invitation answer of the
// bot's own led to (no answer sent since its last window) is a handover to a
// player: handoverToPlayer runs. Off: nothing.
func (p *Party) SlotEvent(ev botclient.Event, now time.Time) {
	if !p.active() {
		return
	}
	switch ev.(type) {
	case botclient.PartySmallWindowAll, botclient.PartySmallWindowAdd, botclient.PartySmallWindowDelete, botclient.PartySmallWindowDeleteAll:
	default:
		return
	}
	answered := p.answered
	p.answered = false
	if slot := p.slot(); slot.Kind != 0 && p.ledByStranger(slot) && p.ClearSlot() && !answered {
		p.handoverToPlayer(now)
	}
}

// ledByStranger reports whether the bot is in a party led by anyone slot does not
// name: under a lead anyone but itself, under a join anyone but itself, its leader
// and its listed members. Names match exactly, never by the bot marker; a leader
// whose name the window has not given yet is not told a stranger.
func (p *Party) ledByStranger(slot Command) bool {
	pt := &p.w.Party
	if !pt.In() || pt.LeaderID == p.w.Self.ObjectID {
		return false
	}
	if slot.Kind == botclient.CommandLead {
		return true
	}
	m := pt.Members[pt.LeaderID]
	return m != nil && m.Name != "" && !slotNames(slot, m.Name)
}
