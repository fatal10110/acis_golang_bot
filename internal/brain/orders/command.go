package orders

import (
	"errors"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Heard takes a chat line at now (the handler "heard" of CreatureSay): a
// whisper from another player that parses as a command goes to the authority,
// other lines never do; any other whisper may get the valuables responder's
// reply (Hooks.WhisperHeard) or a chat reply, a command never does, whoever
// sent it. A craft order, by whisper or in clan chat, goes to the crafting
// hooks: the clan leader's needs no authority. A join goes to the party's hook
// and never to the authority; a bot with no party slot takes it as chat, and a
// duel for a persona that takes none. The sender is the line's object id,
// which the server fills from the speaker.
func (o *Orders) Heard(e botclient.CreatureSay, now time.Time) {
	if o == nil || e.ObjectID == 0 || e.ObjectID == o.w.Self.ObjectID || strings.HasPrefix(e.Name, echoPrefix) {
		return
	}
	switch e.Type {
	case botclient.ChatTell:
	case botclient.ChatClan:
		if o.hooks.HeardClan != nil {
			o.hooks.HeardClan(e, now)
		}
		return
	default:
		return
	}
	t, ok := botclient.ParseTell(e.ObjectID, e.Name, e.Text)
	kind := t.Cmd().Kind()
	if ok && (kind == botclient.WhisperJoin && !o.slotted() || kind == botclient.WhisperDuel && !o.takesDuels()) {
		ok = false
	}
	if !ok {
		if o.hooks.WhisperHeard == nil || !o.hooks.WhisperHeard(e, now) {
			o.chat.Heard(e, now)
		}
		return
	}
	switch kind {
	case botclient.WhisperCraft:
		if o.hooks.HeardCraft != nil {
			o.hooks.HeardCraft(t, now)
		}
		return
	case botclient.WhisperJoin:
		if o.hooks.HeardJoin != nil {
			o.hooks.HeardJoin(t, now)
		}
		return
	case botclient.WhisperDuel:
		if o.hooks.HeardDuel != nil {
			o.hooks.HeardDuel(t, now)
		}
		return
	}
	o.Ask(t, now)
}

// Ask asks the authority about t at now and obeys an answer it gives at once;
// a database check's answer comes later (Obey on the verdicts channel). With
// no authority every command is refused, so an invite me takes the player path
// (Hooks.InviteMe). The crafting's craft order of a player who is not the clan
// leader comes here from Hooks.HeardCraft.
func (o *Orders) Ask(t botclient.Tell, now time.Time) {
	if o == nil {
		return
	}
	a := o.cfg.Authority
	if a == nil {
		if t.Cmd().Kind() == botclient.WhisperInviteMe {
			o.inviteMe(t, now)
		}
		return
	}
	if v, done := a.Ask(t, now, o.verdicts); done {
		o.Obey(v, now)
	}
}

func (o *Orders) inviteMe(t botclient.Tell, now time.Time) {
	if o.hooks.InviteMe != nil {
		o.hooks.InviteMe(t, now)
	}
}

// Obey carries out an authorized command at now and reacts to it (the verdict
// arm). A refused one is dropped, but a refused invite me takes the player path
// (Hooks.InviteMe): a failed check counts as refused.
func (o *Orders) Obey(v botclient.Verdict, now time.Time) {
	if o == nil {
		return
	}
	kind := v.Cmd().Kind()
	if !v.Ok() {
		if kind == botclient.WhisperInviteMe {
			o.inviteMe(v.Tell, now)
		}
		return
	}
	switch kind {
	case botclient.WhisperFollow, botclient.WhisperAssist, botclient.WhisperInviteMe:
		if !o.p.Has(botclient.FeatureParty) {
			o.reply = botclient.TellAction(v.Name(), botclient.ErrNoPartyFeature.Error())
			o.reacts(now)
			return
		}
	}
	switch kind {
	case botclient.WhisperFollow, botclient.WhisperAssist, botclient.WhisperStay, botclient.WhisperGo,
		botclient.WhisperInviteMe, botclient.WhisperLeave:
		// The order, and a GM's invite me or leave, take the bot out of its
		// bot party and clear its slot first: rule "command" sends the
		// withdrawal ahead of any move or reply.
		o.clearSlot()
	}
	switch kind {
	case botclient.WhisperFollow:
		o.st.stay, o.st.roam, o.st.follow = false, false, v.Sender()
	case botclient.WhisperAssist:
		o.st.stay, o.st.assist = false, v.Sender()
	case botclient.WhisperStay:
		o.holdStill()
	case botclient.WhisperGo:
		o.st.stay, o.st.roam, o.st.follow = false, true, 0
		if err := o.goToSpot(v.Cmd().Spot(), now); err != nil {
			o.reply = botclient.TellAction(v.Name(), spotReply(err))
		}
	case botclient.WhisperInviteMe:
		if p := &o.w.Party; !p.In() || p.LeaderID != v.Sender() {
			o.reply = botclient.TellAction(v.Name(), botclient.InviteMeText)
		}
	case botclient.WhisperLeave:
		// The server ignores a withdrawal from no party (server
		// internal/gameserver/network/partymatch.go, withdrawParty), so the
		// bot sends one only from a party, through the withdraw flag: a
		// disband before it goes drops it.
		if o.w.Party.In() {
			o.withdraw = true
		}
	case botclient.WhisperCraft:
		if o.hooks.CraftOrder != nil {
			o.hooks.CraftOrder(v.Tell, now)
		}
	case botclient.WhisperAbandon:
		if o.hooks.AbandonProject != nil {
			o.hooks.AbandonProject()
		}
	case botclient.WhisperLogout:
		o.logoutOrdered(now)
	}
	switch kind {
	case botclient.WhisperFollow, botclient.WhisperAssist, botclient.WhisperStay, botclient.WhisperGo:
		// A whispered order replaces the panel's standing one for the
		// session, and holds it against a lead or a join (ErrWhispered).
		o.pending, o.st.whispered = false, true
	}
	o.reacts(now)
}

func (o *Orders) logoutOrdered(now time.Time) {
	if o.logout != nil {
		o.logout(now)
	}
}

// spotReply is the whispered reply to a go goToSpot refused with err.
func spotReply(err error) string {
	if errors.Is(err, botclient.ErrNoSpots) {
		return botclient.ReplyNoSpots
	}
	return err.Error()
}

// Command carries out a panel command at now and answers it (the mail arm): a
// command refused answers why, one carried out answers nil and brings the next
// decision forward by a reaction delay. A nil Orders answers ErrOff.
func (o *Orders) Command(m botclient.Mail, now time.Time) {
	if o == nil {
		select {
		case m.Answer() <- ErrOff:
		default:
		}
		return
	}
	err := o.panelOrder(m.Cmd(), m.Queued(), now)
	m.Answer() <- err
	if err == nil {
		o.reacts(now)
	}
}

// panelOrder carries out c at now, a standing order in place of the bot's
// orders and its Bot's standing one. A follow or an assist resolves its player
// in sight by name; queued, it waits for the player instead of being refused. A
// standing order carried out and a leave clear the party slot first
// (Hooks.ClearSlot); a refused one keeps it.
func (o *Orders) panelOrder(c botclient.Command, queued bool, now time.Time) error {
	l := o.cfg.Link()
	switch c.Kind {
	case botclient.CommandFollow, botclient.CommandAssist, botclient.CommandLead, botclient.CommandJoin:
		if !o.p.Has(botclient.FeatureParty) {
			return botclient.ErrNoPartyFeature
		}
	}
	stand := c
	switch c.Kind {
	case botclient.CommandStay:
		o.clearSlot()
		o.holdStill()
	case botclient.CommandGo:
		if err := o.goToSpot(c.Arg, now); err != nil {
			return err
		}
		o.clearSlot()
		o.st = state{roam: true}
	case botclient.CommandFollow, botclient.CommandAssist:
		id, name, ok := o.playerInSight(0, c.Arg)
		if !ok && !queued {
			return botclient.ErrNotInSight
		}
		if ok {
			c.Arg = name
		}
		o.clearSlot()
		o.orderPlayer(c.Kind, id)
		o.pending = !ok
		if l != nil {
			l.Stand(c, id)
		}
		return nil
	case botclient.CommandLeave:
		// A partyless bot holding a slot clears it and answers nil. The
		// server ignores a withdrawal from no party (server
		// internal/gameserver/network/partymatch.go, withdrawParty), so the
		// bot sends one only from a party, through the withdraw flag: a
		// disband before it goes drops it.
		cleared := o.clearSlot()
		if !o.w.Party.In() {
			if cleared {
				return nil
			}
			return botclient.ErrNoParty
		}
		o.withdraw = true
		return nil
	case botclient.CommandLogout:
		o.logoutOrdered(now)
		return nil
	case botclient.CommandLead, botclient.CommandJoin:
		if o.st.whispered {
			return botclient.ErrWhispered
		}
		// The slot replaces the panel's standing order as a new panel order
		// does (the present setPartySlot): the stay, roam, follow and assist
		// and the standing order of the link are dropped, the reply and the
		// withdrawal waiting are kept. The party's SetSlot cannot do the
		// first half (state and pending are private here), so the split is
		// fixed: the orders drop their own, the party sets the slot and
		// whatever follows from it.
		o.st = state{}
		o.pending = false
		if l != nil {
			l.Stand(botclient.Command{}, 0)
		}
		if o.hooks.SetSlot != nil {
			o.hooks.SetSlot(c)
		}
		return nil
	case botclient.CommandUnparty:
		if o.hooks.Unparty != nil {
			o.hooks.Unparty()
		}
		return nil
	}
	o.pending = false
	if l != nil {
		l.Stand(stand, 0)
	}
	return nil
}
