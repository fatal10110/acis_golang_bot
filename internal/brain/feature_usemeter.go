package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/outcome"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
)

// usemeter is one of the five packages every brain holds (docs/new-brain.md
// section 1): its entry has no feature, wire runs for every set, and it has no
// always part. Its calls are the brain's part of botclient's usemeter.go.
func init() {
	register(featureEntry{
		place: "usemeter",
		tags:  []string{"usemeter"},
		wire:  wireUsemeter,
	})
}

// wireUsemeter wires the use meter: "meter" before the world applies every
// event (the fighting since the last one), "meterInventory" before it applies
// an InventoryUpdate (the shots and potions it took), and "fightMeter" after it
// (the combat state that holds until the next event). The outcome reads the
// fighting minutes through its hook, and the potions drunk are told to it
// directly. The supplies the meter sizes are read by the features above
// (shots, supplytrip, shop, budget, ...), which set its Hooks.
func wireUsemeter(b *Brain) {
	m := valueOf(b, "usemeter", func() *usemeter.Meter {
		return usemeter.New(usemeter.Deps{
			World: b.world, Persona: &b.cfg.Persona, Travel: b.cfg.Travel,
			Outcome: peek[*outcome.Outcome](b, "outcome"),
		})
	})
	if h := peek[*outcome.Outcome](b, "outcome").Hooks(); h != nil {
		h.Fought = m.Fought
	}
	b.handleEvery("meter", func(_ botclient.Event, now time.Time) { m.Accrue(now) })
	handleKind(b, "meterInventory", func(e botclient.InventoryUpdate, _ time.Time) { m.Spent(e) })
	b.handleEvery("fightMeter", func(botclient.Event, time.Time) { m.Fight() })
}
