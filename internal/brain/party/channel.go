package party

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// ChannelRule is rule "channel": it keeps the bot's command channel known while it
// is in one: the overview first, then each other party's member list, and in an
// arena each again once ChannelRefresh old (a party's new leader, or a member who
// joined it, is not reported). One ask per ChannelAskGap. Off: no match.
//
// Pacing: neither RequestUserCommand nor RequestExMPCCShowPartyMembersInfo has a
// server gate (client_ingame.go handleRequestUserCommand, network/party_channel.go
// requestChannelPartyMembers): the frame bucket (Deps.Allow) bounds them,
// ChannelAskGap spaces any two of them, ChannelRetry an unanswered one, and
// ChannelRefresh the lists the bot keeps up to date in an arena.
//
// The channel's mate (the present channelMate) is World.Channel.Mate, which pvp
// reads directly; the party has no method for it. ChannelParty.Due is botclient's
// own, shared with the present brain.
func (p *Party) ChannelRule(now time.Time) (Action, bool) {
	if !p.active() {
		return Action{}, false
	}
	c := &p.w.Channel
	if !c.Open || !c.AskedAt().IsZero() && now.Sub(c.AskedAt()) < botclient.ChannelAskGap {
		return Action{}, false
	}
	arena := p.pvp.InArena(now)
	if !c.Listed() || arena && now.Sub(c.ListedAt()) >= botclient.ChannelRefresh {
		switch {
		case c.ListAsked().IsZero() || now.Sub(c.ListAsked()) >= botclient.ChannelRetry:
			a := frame(botclient.ActChannelAsk, botwire.EncodeRequestUserCommand(botclient.UserCommandChannelList))
			if !p.permits(a, now) {
				return Action{}, false
			}
			c.SetListAsked(now)
			c.SetAskedAt(now)
			return a, true
		case !c.Listed():
			return Action{}, false
		}
	}
	var due int32
	for leader, cp := range c.Parties {
		if leader == p.w.Self.ObjectID || view.PartyMate(p.w, leader) || !cp.Due(arena, now) {
			continue
		}
		if due == 0 || leader < due {
			due = leader
		}
	}
	if due == 0 {
		return Action{}, false
	}
	a := frame(botclient.ActChannelAsk, botwire.EncodeRequestExMPCCShowPartyMembersInfo(due))
	if !p.permits(a, now) {
		return Action{}, false
	}
	c.Parties[due].SetAskedAt(now)
	c.SetAsked(due)
	c.SetAskedAt(now)
	return a, true
}
