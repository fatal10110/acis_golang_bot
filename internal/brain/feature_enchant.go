package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/enchant"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
)

// The enchanting's entry (docs/new-brain.md sections 1 and 5, docs/new-brain/enchant.md):
// rule "enchant" (a row of the play table with no filter flag), the handlers of the
// server's ChooseInventoryItem and EnchantResult, the sent hook of the scroll's UseItem and
// of the request, and the exchange as a counted town errand of the kernel's list (the
// status does not name it).
//
// It sets no hook of a package below it. The hook it offers, StoreActive, is set by the
// store feature in its own wire call (peek[*enchant.Enchant](b, "enchant").Hooks()); a nil
// one is the store off. The town test the party, the supply trip and the town hops read
// (Enchant.InTown) is not published through the kernel yet: docs/new-brain/enchant.md.
func init() {
	register(featureEntry{place: "enchant", feature: botclient.FeatureEnchant, tags: []string{"enchant"}, wire: wireEnchant})
}

func wireEnchant(b *Brain) {
	e := valueOf(b, "enchant", func() *enchant.Enchant {
		return enchant.New(enchant.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
			Combat: peek[*combat.Combat](b, "combat"), Gear: peek[*gear.Gear](b, "gear"), Log: b.log,
		})
	})
	b.addErrand(e.Errand())
	b.supplyRule(botclient.FeatureEnchant, "enchant", rule{run: e.Rule})
	handleKind(b, "enchantChosen", func(ev botclient.ChooseInventoryItem, _ time.Time) { e.Chosen(ev) })
	handleKind(b, "enchantResult", func(ev botclient.EnchantResult, now time.Time) { e.Result(ev, now) })
	b.supplySent("enchSent", []botclient.ActionKind{botclient.ActUseItem, botclient.ActEnchant}, e.Sent)
}
