package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/prompts"
)

// The prompts feature's entry (docs/new-brain.md section 1 and section 5,
// "Prompts, goal and idle"): rule "prompt" in both tables and the send hooks
// that close the prompts its answers answered. The features it calls above
// it (party, partyrooms, trade) set its hooks from their own entries with
// peek[*prompts.Prompts](b, "prompts"); while they are off the prompts
// answer as the present brain does with them off.

func init() {
	register(featureEntry{place: "prompts", feature: botclient.FeaturePrompts, tags: []string{"prompts"}, wire: wirePrompts})
}

func wirePrompts(b *Brain) {
	p := valueOf(b, "prompts", func() *prompts.Prompts {
		return prompts.New(b.world, &b.cfg.Persona, &b.cfg, b.log)
	})
	r := rule{run: p.Rule}
	b.supplyRule(botclient.FeaturePrompts, "prompt", r)
	b.supplyStoreRule(botclient.FeaturePrompts, "prompt", r)
	sent := func(a botclient.Action, _ time.Time) { p.Sent(a) }
	// The hook always runs for the three answers, ahead of the features' own
	// sent hooks (which read the prompt); Prompts.Sent closes the room
	// invitation and the trade request only while partyrooms or trade is off.
	b.supplySent("answerPartySent", []botclient.ActionKind{botclient.ActAnswerParty, botclient.ActRoomAnswer, botclient.ActAnswerTrade}, sent)
	b.supplySent("answerClanSent", []botclient.ActionKind{botclient.ActAnswerClan}, sent)
}
