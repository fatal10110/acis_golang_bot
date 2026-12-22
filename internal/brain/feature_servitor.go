package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/rest"
	"github.com/fatal10110/acis_golang_bot/internal/brain/servitor"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
)

// The servitor feature's entry (docs/new-brain.md section 1): the rows
// "servitor" and "summon", the gate before the first rule, the handlers of the
// server's answers that touch the servitor and the two send hooks, and the
// facts of it the features below read: combat's order, lead and stop, and the
// servitor the spots' model counts.

func init() {
	register(featureEntry{place: "servitor", feature: botclient.FeatureServitor, tags: []string{"servitor"}, wire: wireServitor})
}

func wireServitor(b *Brain) {
	c := peek[*combat.Combat](b, "combat")
	sp := peek[*spots.Spots](b, "spots")
	s := valueOf(b, "servitor", func() *servitor.Servitor {
		return servitor.New(servitor.Deps{
			World: b.world, Persona: &b.cfg.Persona, Travel: b.cfg.Travel,
			Build:  func() facts.Build { return b.built },
			Combat: c, Spots: sp, Rest: peek[*rest.Rest](b, "rest"), Log: b.log,
		})
	})
	if h := c.Hooks(); h != nil {
		h.ServitorOrder, h.ServitorLeading, h.ServitorStop = s.Order, s.Leading, s.Stop
	}
	if h := sp.Hooks(); h != nil {
		h.Servitor = s.Model
	}
	// The summon after rest and the servitor's own row after the heals, as the
	// present table orders them; the gate runs before the first rule.
	b.supplyRule(botclient.FeatureServitor, "servitor", rule{run: s.RuleServitor})
	b.supplyRule(botclient.FeatureServitor, "summon", rule{run: s.RuleSummon})
	b.supplyCall("summonGate", s.Gate)

	handleKind(b, "servitorRefused", s.Message)
	handleKind(b, "servitorBuffCanceled", s.BuffCanceled)
	handleKind(b, "servitorDied", s.Died)
	handleKind(b, "servitorBuffStarted", s.BuffStarted)
	handleKind(b, "pet", func(e botclient.PetInfo, _ time.Time) { s.Pet(e) })
	b.supplySent("upkeepSent", []botclient.ActionKind{botclient.ActCast}, s.UpkeepSent)
	b.supplySent("servitorSent", []botclient.ActionKind{botclient.ActServitorAttack, botclient.ActServitorStop}, s.OrderSent)
}
