package brain

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/duels"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partybuffer"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
)

// The duels feature's entry (docs/new-brain.md sections 1 and 5; docs/new-brain/
// duels.md): the row "duel". It is the always-on part of its feature, as the
// present brain's row is (always: true): present for every set, it declines a
// duel challenge a persona that takes no duels is asked, and it fights the duel a
// party member is taken into by its leader's acceptance whatever the member's
// persona names. It has no wire: the whole of the feature is the always part,
// which also sets pvp's Hooks.PartyDuelLive (a field write, not a supply), so
// the fight rule's rule 1 knows the party duel's foes. The answer to a challenge
// a persona takes is the player hunting's (duels.Hooks.Answer, which playerhunting
// sets); pvp's sent hook "duelAnswerSent" closes the challenge once an answer goes.
//
// The value is built with the kernel's one sit/stand toggle by pointer, not
// through sitStand: the always part supplies no sent hook, and the walker's
// record of the toggle sent is the kernel's, wired by the first feature of the
// set that has a walker.

func init() {
	register(featureEntry{place: "duels", feature: botclient.FeatureDuels, tags: []string{"duels"}, always: alwaysDuels})
}

// duelsOf is the value of the place, built by the always part for every set.
func duelsOf(b *Brain) *duels.Duels {
	return valueOf(b, "duels", func() *duels.Duels {
		return duels.New(duels.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
			Pvp: peek[*pvp.Pvp](b, "pvp"), Combat: peek[*combat.Combat](b, "combat"),
			Orders: peek[*orders.Orders](b, "orders"), Buffer: peek[*partybuffer.PartyBuffer](b, "partybuffer"),
			Stand: &b.kernelValues().stand,
		})
	})
}

func alwaysDuels(b *Brain) {
	d := duelsOf(b)
	b.supplyRule(botclient.FeatureDuels, "duel", rule{run: d.Rule})
	if h := peek[*pvp.Pvp](b, "pvp").Hooks(); h != nil {
		h.PartyDuelLive = d.PartyDuelLive
	}
}
