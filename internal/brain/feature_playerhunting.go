package brain

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/duels"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/playerhunting"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
)

// The player hunting's entry (docs/new-brain.md sections 1 and 5; docs/new-brain/
// playerhunting.md): the rows "hunt" and "challenge" of the play table and the
// sent hook "challengeSent" (the bot's own RequestDuelStart). It sets what it
// owns of the features below it: the duels' answer (duels.Hooks.Answer, the D71
// interface "answerDuel"), orders' HeardDuel, pvp's DuelRefused, UnableToDuel and
// WhisperDropped and party's Hunted; each of those is nil, the feature off, where
// the feature below is not named. The arena trip and the siege fields it reads are
// pvp's hooks, which the arena and siege features set.

func init() {
	register(featureEntry{place: "playerhunting", feature: botclient.FeaturePlayerHunting, tags: []string{"playerhunting"}, wire: wirePlayerHunting})
}

func wirePlayerHunting(b *Brain) {
	p := peek[*pvp.Pvp](b, "pvp")
	h := valueOf(b, "playerhunting", func() *playerhunting.PlayerHunting {
		return playerhunting.New(playerhunting.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
			Pvp: p, Combat: peek[*combat.Combat](b, "combat"), Spots: peek[*spots.Spots](b, "spots"),
			Party: peek[*party.Party](b, "party"), Orders: peek[*orders.Orders](b, "orders"),
			Errand: b.errandFact, Rand: b.rng, Build: func() facts.Build { return b.built }, Stand: b.sitStand(),
		})
	})
	b.supplyRule(botclient.FeaturePlayerHunting, "hunt", rule{run: h.HuntRule})
	b.supplyRule(botclient.FeaturePlayerHunting, "challenge", rule{run: h.ChallengeRule})
	b.supplySent("challengeSent", []botclient.ActionKind{botclient.ActDuelStart}, h.ChallengeSent)
	if d := peek[*duels.Duels](b, "duels").Hooks(); d != nil {
		d.Answer = h.AnswerDuel
	}
	if o := peek[*orders.Orders](b, "orders").Hooks(); o != nil {
		o.HeardDuel = h.HeardDuel
	}
	if ph := p.Hooks(); ph != nil {
		ph.DuelRefused, ph.UnableToDuel, ph.WhisperDropped = h.DuelRefused, h.UnableToDuel, h.WhisperDropped
	}
	if ph := peek[*party.Party](b, "party").Hooks(); ph != nil {
		ph.Hunted = h.Hunted
	}
}
