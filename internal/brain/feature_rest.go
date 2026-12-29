package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/rest"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The rest feature's entry (docs/new-brain.md section 1): the row "rest" with
// the cause the dashboard counts it by, the sit/stand toggle it takes from the
// kernel, and the fact combat reads of it (Hooks.RestWithheld).

func init() {
	register(featureEntry{place: "rest", feature: botclient.FeatureRest, tags: []string{"rest"}, wire: wireRest})
}

func wireRest(b *Brain) {
	r := valueOf(b, "rest", func() *rest.Rest {
		return rest.New(rest.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
			Build: func() facts.Build { return b.built },
			// The one toggle window, shared with every feature that stands the
			// bot up.
			Stand:  b.sitStand(),
			Combat: peek[*combat.Combat](b, "combat"), Spots: peek[*spots.Spots](b, "spots"),
			Hooks: rest.Hooks{
				Slot: func() botclient.Command { return view.Slot(&b.cfg) },
				// The walker is built after the features it asks.
				InWater: func(now time.Time) bool { return b.walker().InWater(now) },
			},
		})
	})
	// The party's gap holds off the MP rest combat's fight would otherwise
	// cast under: combat reads it where it was wired first.
	if h := peek[*combat.Combat](b, "combat").Hooks(); h != nil {
		h.RestWithheld = r.Withheld
	}
	// A decision of the row is counted by its cause beside the rule, as the
	// present brain counts it: the first row to match ends the decision
	// (decideRules), so the causes of a preset add up to its rest rule count.
	b.supplyRule(botclient.FeatureRest, "rest", rule{run: func(now time.Time) (botclient.Action, bool) {
		a, ok := r.Rule(now)
		if ok {
			b.metrics.RestCause(b.cfg.Preset(), r.Cause())
		}
		return a, ok
	}})
}
