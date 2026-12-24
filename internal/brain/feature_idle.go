package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/idle"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
)

// The idle feature's entry (docs/new-brain.md section 1): rule "idle", the
// last row of the play table (the store table has no such row), the anchor the
// drift stays around (set at the session's start, by the bot's own teleport
// and by the spots' arrival and give-up, Hooks.Anchor) and the walker and the
// sit/stand toggle it takes from the kernel. The centre of a bot that lives in
// town is the town hops' fact (idle.Hooks.Town): the anchor with no town hops.

func init() {
	register(featureEntry{place: "idle", feature: botclient.FeatureIdle, tags: []string{"idle"}, wire: wireIdle})
}

func wireIdle(b *Brain) {
	i := valueOf(b, "idle", func() *idle.Idle {
		return idle.New(idle.Deps{
			World: b.world, Persona: &b.cfg.Persona, Rand: b.rng, Walker: b.walker(), Stand: b.sitStand(),
			Combat: peek[*combat.Combat](b, "combat"),
		})
	})
	b.supplyRule(botclient.FeatureIdle, "idle", rule{run: i.Rule})
	b.starts = append(b.starts, i.Start)
	// The own teleport is walk's ownWarp fact.
	handleKind(b, "anchor", func(e facts.OwnWarp, _ time.Time) { i.Warped(e) })
	// Spots wires before idle: where the bot arrived at its spot, or was held
	// in town, is the new anchor (nil with spots off: nothing moves it).
	if h := peek[*spots.Spots](b, "spots").Hooks(); h != nil {
		h.Anchor = i.Anchor
	}
}
