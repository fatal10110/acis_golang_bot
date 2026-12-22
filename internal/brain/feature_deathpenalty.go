package brain

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/deathpenalty"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// The death penalty feature's entry (docs/new-brain.md section 1 and section
// 5): the row "recover" in the play table. It sets no hook: what it needs from
// the shop, Hooks.Floor, is set by the shop's entry, and the answers the supply
// trip and the shop take of it (Trip, Wants, Keeps) are read through
// peek[*deathpenalty.Deathpenalty](b, "deathpenalty"). The records of the
// penalty's change (penaltyLog, deathMark) are the death feature's. With combat
// off the row never matches.

func init() {
	register(featureEntry{place: "deathpenalty", feature: botclient.FeatureDeathPenalty, tags: []string{"deathpenalty"}, wire: wireDeathPenalty})
}

func wireDeathPenalty(b *Brain) {
	p := valueOf(b, "deathpenalty", func() *deathpenalty.Deathpenalty {
		return deathpenalty.New(deathpenalty.Deps{
			World: b.world, Persona: &b.cfg.Persona, Travel: b.cfg.Travel,
			Combat: peek[*combat.Combat](b, "combat"), TripStart: peek[*trip.Trip](b, "trip").TripStart,
		})
	})
	b.supplyRule(botclient.FeatureDeathPenalty, "recover", rule{run: p.Rule})
}
