package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spoil"
)

// The spoil feature's entry (docs/new-brain.md section 1): rule "sweep" in the
// play table (the store table has no such row), the handler of the server's
// answers to a Spoil and a Sweeper cast, the forget of a deleted monster, and
// the fact combat's Spoil step asks (Hooks.Spoilable). With combat off there
// is no hook to set and the sweep rule never matches.

func init() {
	register(featureEntry{place: "spoil", feature: botclient.FeatureSpoil, tags: []string{"spoil"}, wire: wireSpoil})
}

func wireSpoil(b *Brain) {
	c := peek[*combat.Combat](b, "combat")
	s := valueOf(b, "spoil", func() *spoil.Spoil {
		return spoil.New(spoil.Deps{
			World: b.world, Travel: b.cfg.Travel, Build: func() facts.Build { return b.built },
			Combat: c, Stand: b.sitStand(),
		})
	})
	if h := c.Hooks(); h != nil {
		h.Spoilable = s.Spoilable
	}
	b.supplyRule(botclient.FeatureSpoil, "sweep", rule{run: s.Rule})
	// One handler on three lists: the SystemMessage arm (before castOutcome),
	// the Die arm (after corpse) and the own cast answered (after castAt).
	b.handle("spoil", func(ev any, now time.Time) {
		switch e := ev.(type) {
		case botclient.SystemMessage:
			s.Message(e, now)
		case botclient.Die:
			s.Died(e, now)
		case facts.OwnCastAnswered:
			s.OwnCast(e)
		}
	}, botclient.SystemMessage{}, botclient.Die{}, facts.OwnCastAnswered{})
	handleKind(b, "forgetSpoil", func(e botclient.DeleteObject, _ time.Time) { s.Forget(e.ObjectID) })
}
