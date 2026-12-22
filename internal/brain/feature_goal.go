package brain

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/goal"
)

// The goal feature's entry (docs/new-brain.md section 1): rule "goal" in the
// play table; the store table has no such row.

func init() {
	register(featureEntry{place: "goal", feature: botclient.FeatureGoal, tags: []string{"goal"}, wire: wireGoal})
}

func wireGoal(b *Brain) {
	g := valueOf(b, "goal", func() *goal.Goal { return goal.New(b.world, &b.cfg.Persona) })
	b.supplyRule(botclient.FeatureGoal, "goal", rule{run: g.Rule})
}
