package botregistry

import "github.com/fatal10110/acis_golang_bot/internal/botparty"

// Traits are the party traits a preset gives its bots, the botparty.Candidate
// fields of the same names (composition.md, "TR1"). Whether a bot plays in a
// party at all is not one: its persona says (botclient.Status.PartyOff).
type Traits struct {
	SeatsHealer, PlaysSupport, KeepersOnly, ReceivesByTargets bool
}

// namedTraits are the traits of the presets that have some, by their names:
// what a Config or OrganizerConfig without a PresetTraits hook takes.
func namedTraits(preset string) Traits {
	support, workshop := preset == botparty.PresetSupport, preset == botparty.PresetWorkshop
	return Traits{SeatsHealer: support, PlaysSupport: support, KeepersOnly: workshop, ReceivesByTargets: workshop}
}
