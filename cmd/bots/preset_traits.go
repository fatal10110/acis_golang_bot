package main

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// traits are the party traits p's parts give its bots (composition.md,
// "TR1"): healer's, a healer of the Support role; workshopStore's, a workshop
// that keeps its party's loot and receives a hunt's items by its hunt targets.
func (p preset) traits() botregistry.Traits {
	heals, keeps := p.has(healer), p.has(workshopStore)
	return botregistry.Traits{SeatsHealer: heals, PlaysSupport: heals, KeepersOnly: keeps, ReceivesByTargets: keeps}
}

// traitsOf gives the traits of the preset of ps named name, the hook of
// botregistry.Config.PresetTraits and OrganizerConfig.PresetTraits; none for
// a name ps does not hold. The hook only reads ps.
func traitsOf(ps []preset) func(name string) botregistry.Traits {
	return func(name string) botregistry.Traits {
		i := slices.IndexFunc(ps, func(p preset) bool { return p.name == name })
		if i < 0 {
			return botregistry.Traits{}
		}
		return ps[i].traits()
	}
}
