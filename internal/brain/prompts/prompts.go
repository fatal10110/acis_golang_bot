// Package prompts holds rule "prompt" of the new brain (docs/new-brain.md
// section 1, layer 1, and section 5, "Prompts, goal and idle"; #1157), the
// port of botclient's rulePrompt: an open prompt waits for the persona's
// answer. A party invitation still answerable is accepted or declined at once,
// per the party slot, else the persona; then a room invitation, a clan
// invitation, a trade request and an open trade; the restart prompt opens only
// while dead, so rule "dead" answers it first.
//
// Four places of it call a feature above it (party, partyrooms, trade, the
// errands): each is a hook the feature's entry sets through peek when it is
// on, and each answers as that feature being off while nil (SetOnErrand,
// SetStrandLeft, SetRoom, SetTrade). Everything is owned by the brain's
// goroutine; nothing here starts a goroutine or sends. Every exported method
// is safe on a nil receiver and answers as a prompts feature that is off.
package prompts

import (
	"log/slog"
	"time"

	"github.com/fatal10110/acis_golang/shared/network/wireconst"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// lootFindersKeepers is the party loot rule a workshop joins (partylead.go's
// constant of the same name).
const lootFindersKeepers = int32(wireconst.LootFindersKeepers)

// Prompts is one session's rule "prompt".
type Prompts struct {
	world   *botclient.World
	persona *botclient.Persona
	cfg     *botclient.BrainConfig
	log     *slog.Logger

	// onErrand reports whether an errand or a trip runs (the errand fact);
	// nil: none does.
	onErrand func() bool
	// strandLeft reports whether the bot left the leader's party as
	// stranding it (party's fact); nil: it did not.
	strandLeft func(leader string, now time.Time) bool
	// room is partyrooms' answer to a room invitation (D71, the present
	// answerRoomInvite): the action to send and whether the invitation was
	// pending. Nil: partyrooms is off, and the invitation is declined.
	room func(now time.Time) (botclient.Action, bool)
	// trade is trade's rule 2 half (D71, the present ruleTrade): it answers
	// a pending request, then holds the bot in an open trade. Nil: trade is
	// off, and a request is declined with no trade to hold.
	trade func(now time.Time) (botclient.Action, bool)
}

// New returns rule "prompt" of a bot in world w with persona p and the
// configuration cfg (its party slot and the travel map the workshop reads).
func New(w *botclient.World, p *botclient.Persona, cfg *botclient.BrainConfig, log *slog.Logger) *Prompts {
	return &Prompts{world: w, persona: p, cfg: cfg, log: log}
}

// SetOnErrand gives the prompts the errand fact: whether an errand or a trip
// runs.
func (p *Prompts) SetOnErrand(f func() bool) {
	if p != nil {
		p.onErrand = f
	}
}

// SetStrandLeft gives the prompts party's fact: whether the bot left leader's
// party as stranding it.
func (p *Prompts) SetStrandLeft(f func(leader string, now time.Time) bool) {
	if p != nil {
		p.strandLeft = f
	}
}

// SetRoom gives the prompts partyrooms' answer to a room invitation.
func (p *Prompts) SetRoom(f func(now time.Time) (botclient.Action, bool)) {
	if p != nil {
		p.room = f
	}
}

// SetTrade gives the prompts trade's answer to a trade request and its hold
// of an open trade.
func (p *Prompts) SetTrade(f func(now time.Time) (botclient.Action, bool)) {
	if p != nil {
		p.trade = f
	}
}

// Rule is rule "prompt".
func (p *Prompts) Rule(now time.Time) (botclient.Action, bool) {
	if p == nil {
		return botclient.Action{}, false
	}
	w := p.world
	if inv := w.Prompts.Party; inv.Pending(now) {
		return p.answerParty(view.Slot(p.cfg), view.Leaders(p.cfg), inv, now), true
	}
	if a, ok := p.answerRoom(now); ok {
		return a, true
	}
	if inv := w.Prompts.Clan; inv.Pending(now) {
		join := p.persona.JoinClan
		return botclient.AnswerClanAction(join != nil && inv.Requester != "" && join(w, inv.Requester, inv.Clan, now)), true
	}
	if a, ok := p.answerTrade(now); ok {
		return a, true
	}
	if !w.Prompts.Restart.Open {
		return botclient.Action{}, false
	}
	if p.persona.Answer != nil {
		return p.persona.Answer(w, now), true
	}
	return botclient.Action{}, true
}

// answerParty answers a party invitation still answerable: the named leader
// of the party slot is accepted, another leader of this run is declined (a
// workshop that would join a party of another loot rule declines it too,
// #1008), and any other requester is the persona's.
func (p *Prompts) answerParty(slot botclient.Command, leaders map[string]bool, inv botclient.PartyInvite, now time.Time) botclient.Action {
	if accept, ok := view.SlotAnswer(slot, leaders, inv.Requester); ok {
		if accept && view.Workshops(p.persona, p.cfg.Travel) && inv.Loot != lootFindersKeepers {
			// A workshop joins a party formed finders keepers only (#1008).
			p.log.Info("party invitation declined: a workshop joins finders keepers only", "leader", inv.Requester, "loot", inv.Loot)
			accept = false
		}
		return botclient.AnswerPartyAction(accept)
	}
	join := p.persona.JoinParty
	return botclient.AnswerPartyAction(join != nil && p.persona.Has(botclient.FeatureParty) && !p.errand() &&
		!p.stranded(inv.Requester, now) && join(p.world, inv.Requester, now))
}

func (p *Prompts) errand() bool { return p.onErrand != nil && p.onErrand() }

func (p *Prompts) stranded(leader string, now time.Time) bool {
	return p.strandLeft != nil && p.strandLeft(leader, now)
}

// answerRoom is partyrooms' answer to a room invitation, or with it off the
// decline of one pending: a bot that plays no party rooms joins none
// (partymatch.go mayAnswerRoom).
func (p *Prompts) answerRoom(now time.Time) (botclient.Action, bool) {
	if p.room != nil {
		return p.room(now)
	}
	if !p.world.Prompts.Room.Pending(now) {
		return botclient.Action{}, false
	}
	var a botclient.Action
	a.SetKind(botclient.ActRoomAnswer)
	a.SetPayload(botwire.EncodeAnswerJoinPartyRoom(false))
	return a, true
}

// answerTrade is trade's answer to a request and its hold of an open trade,
// or with it off the decline of a request pending: no goods, no trade. That
// differs from the present brain for an exempt partner (every known GM,
// Authority.Hooks): its acceptTrade has no check of the trade feature and
// accepts them, so a hunter takes a GM's trade there and declines it here
// until trade's own PR answers (#1157, #1158).
func (p *Prompts) answerTrade(now time.Time) (botclient.Action, bool) {
	if p.trade != nil {
		return p.trade(now)
	}
	if !p.world.Prompts.Trade.Pending(now) {
		return botclient.Action{}, false
	}
	var a botclient.Action
	a.SetKind(botclient.ActAnswerTrade)
	a.SetPayload(botwire.EncodeAnswerTradeRequest(false))
	return a, true
}

// Sent takes an answer of the bot that went out: the server takes the
// invitation or request with the first answer, so the prompt it answers is
// closed. The room invitation's and the trade request's are closed by their
// features' own sent calls when those are on (they read the prompt first),
// and here when they are off.
func (p *Prompts) Sent(a botclient.Action) {
	if p == nil {
		return
	}
	pr := &p.world.Prompts
	switch a.Kind() {
	case botclient.ActAnswerParty:
		pr.Party = botclient.PartyInvite{}
	case botclient.ActAnswerClan:
		pr.Clan = botclient.ClanInvite{}
	case botclient.ActRoomAnswer:
		if p.room == nil {
			pr.Room = botclient.RoomInvite{}
		}
	case botclient.ActAnswerTrade:
		if p.trade == nil {
			pr.Trade = botclient.TradeInvite{}
		}
	}
}
