package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/corpse"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spoil"
)

// The corpse feature's entry (docs/new-brain.md section 1): rule "corpse" in the
// play table (right after "sweep"), and the handler of the server's refusals of
// a corpse cast, the monster's death, the bot's own cast answered and the
// forget of a deleted corpse. It sets no hook: it reads combat, spoil, pvp and
// view. With combat off the rule never matches; with pvp off Corpse Burst is
// never cast; with spoil off no corpse is spoiled.

func init() {
	register(featureEntry{place: "corpse", feature: botclient.FeatureCorpseCasts, tags: []string{"corpse"}, wire: wireCorpse})
}

func wireCorpse(b *Brain) {
	c := valueOf(b, "corpse", func() *corpse.Corpse {
		return corpse.New(corpse.Deps{
			World: b.world, Travel: b.cfg.Travel, Build: func() facts.Build { return b.built },
			Combat: peek[*combat.Combat](b, "combat"), Spoil: peek[*spoil.Spoil](b, "spoil"),
			Pvp: peek[*pvp.Pvp](b, "pvp"), Stand: b.sitStand(),
		})
	})
	b.supplyRule(botclient.FeatureCorpseCasts, "corpse", rule{run: c.Rule})
	// One handler on four lists: the SystemMessage arm (before castOutcome),
	// the Die arm (before spoil, which forgets its marks), the DeleteObject arm
	// and the own cast answered (after castAt).
	b.handle("corpse", func(ev any, now time.Time) {
		switch e := ev.(type) {
		case botclient.SystemMessage:
			c.Message(e, now)
		case botclient.Die:
			c.Died(e, now)
		case botclient.DeleteObject:
			c.Forget(e.ObjectID)
		case facts.OwnCastAnswered:
			c.OwnCast(e)
		}
	}, botclient.SystemMessage{}, botclient.Die{}, botclient.DeleteObject{}, facts.OwnCastAnswered{})
}
