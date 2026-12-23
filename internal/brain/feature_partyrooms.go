package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partyclaim"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partyrooms"
	"github.com/fatal10110/acis_golang_bot/internal/brain/prompts"
)

// The party rooms' entry (docs/new-brain.md sections 1 and 5; docs/new-brain/
// partyrooms.md): the row "rooms" of the play table, the handler "room" (the
// answers to the bot's room requests: PartyMatchList, PartyMatchDetail,
// ExClosePartyRoom, and the refusal 1413 of a SystemMessage, after Apply) and the
// send hook "roomSent" (the six room requests). It sets the prompts' answer to a
// room invitation (prompts.SetRoom); while it is off the prompts decline one.
//
// The row has no stop of its own: the claim and the room join it holds are given
// back by partyclaim's end call, which runs for every set (feature_partyclaim.go),
// as the present brain's stop of the row does whatever the persona names.
//
// The store sets Hooks.StoreOpen from its own wire call
// (peek[*partyrooms.Rooms](b, "partyrooms").Hooks()); the arena trip and the
// other errands are in the kernel's errand fact as their features land.

func init() {
	register(featureEntry{place: "partyrooms", feature: botclient.FeaturePartyRooms, tags: []string{"partyrooms"}, wire: wirePartyRooms})
}

var roomKinds = []botclient.ActionKind{
	botclient.ActRoomList, botclient.ActRoomJoin, botclient.ActRoomExit, botclient.ActRoomWithdraw,
	botclient.ActRoomRelist, botclient.ActRoomAnswer,
}

func wirePartyRooms(b *Brain) {
	r := valueOf(b, "partyrooms", func() *partyrooms.Rooms {
		return partyrooms.New(partyrooms.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
			Party: peek[*party.Party](b, "party"), Errand: b.errandFact, Rand: b.rng,
			Ask: peek[*partyclaim.Claims](b, "partyclaim").Ask(),
		})
	})
	b.supplyRule(botclient.FeaturePartyRooms, "rooms", rule{run: r.Rule})
	peek[*prompts.Prompts](b, "prompts").SetRoom(r.AnswerInvite)
	b.handle("room", func(ev any, now time.Time) { r.Event(ev.(botclient.Event), now) },
		botclient.PartyMatchList{}, botclient.PartyMatchDetail{}, botclient.ExClosePartyRoom{}, botclient.SystemMessage{})
	b.supplySent("roomSent", roomKinds, r.Sent)
}
