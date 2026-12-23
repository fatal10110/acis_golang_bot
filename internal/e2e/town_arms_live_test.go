package e2e

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// The arms of the town scenarios (#1161): the hunter with the town errands
// (botclient.HunterTownPersona) on the present brain and on the new one, the
// same persona and the same steps and assertions on both, so a difference
// between the two is the brain's; the zero arm (armPresent) is the scenario's
// own persona on the present brain, its test unchanged. The suffixes are the
// supplies' arms: the town scenarios' account groups are not theirs, and an
// account name is at most 14 characters (a suffix is one).
var (
	armTownPresent  = supplyArm{suffix: "h", persona: botclient.HunterTownPersona}
	armTownNewBrain = supplyArm{suffix: "n", persona: botclient.HunterTownPersona, session: brain.Session}
)

// suppliesOff keeps the supplies out of a scenario's budget when its subject is
// another errand: the hunter's use meter sizes the shots, the potions and the
// scrolls it buys (a Damage role fights, the default persona's Support role
// uses few), and its trip to the grocer would spend the adena a gear or arrow
// purchase is given. The scenario's own tuning follows. A persona default
// (D6), as multisellErrands leaves the supplies.
func suppliesOff(p *botclient.Persona) {
	p.Supply = botclient.SupplyPolicy{}
	p.Shop.Restock, p.Shop.Comfort = nil, false
}

// party is the persona of a scenario that plays partyPersona (DefaultPersona
// without the errands that outrank its subject and without idle drift): the
// scenario's own for the zero arm, the arm's persona with the same cut else.
func (a supplyArm) party() botclient.Persona {
	if a.persona == nil {
		return partyPersona()
	}
	p := a.persona()
	cutErrands(&p)
	return p
}
