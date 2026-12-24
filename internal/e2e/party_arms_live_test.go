package e2e

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// The arms of the party scenarios (#1162): the hunter in a party
// (botclient.HunterPartyPersona) on the present brain and on the new one, the same persona and the
// same steps and assertions on both, so a difference between the two is the brain's; the zero arm
// (armPresent) is the scenario's own persona (partyPersona, bpLeaderPersona) on the present brain,
// its test unchanged. The suffixes are the town arms': a party scenario's account groups are not
// theirs, and an account name is at most 14 characters (a suffix is one).
var (
	armPartyPresent  = supplyArm{suffix: "h", persona: botclient.HunterPartyPersona}
	armPartyNewBrain = supplyArm{suffix: "n", persona: botclient.HunterPartyPersona, session: brain.Session}
)

// member is the persona of a member of a party, the scenario's partyPersona on the zero arm: the
// arm's persona cut as partyPersona is (party) and in the Support role as partyPersona plays it,
// which the mystic members and the buffs, heals and assists of the scenarios need (a Damage role
// does not learn Heal); the supplies are off (suppliesOff), as the town arms' are for a scenario
// whose subject is not them.
func (a supplyArm) member() func() botclient.Persona {
	if a.persona == nil {
		return partyPersona
	}
	return func() botclient.Persona {
		p := a.party()
		p.Role = botclient.RoleSupport
		suppliesOff(&p)
		return p
	}
}

// leader is the persona of the leader of a bot party, bpLeaderPersona on the zero arm: the arm's
// persona cut as partyPersona is, in the Damage role (D25), the supplies off.
func (a supplyArm) leader() func() botclient.Persona {
	if a.persona == nil {
		return bpLeaderPersona
	}
	return func() botclient.Persona {
		p := a.party()
		p.Role = botclient.RoleDamage
		suppliesOff(&p)
		return p
	}
}
