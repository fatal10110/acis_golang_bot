package e2e

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// The arms of the crafter's and the clan member's scenarios (#1164): the hunter at the clan's
// crafting (botclient.HunterCraftPersona) on the present brain and on the new one, the same persona
// and the same steps and assertions on both, so a difference between the two is the brain's; the
// zero arm (armPresent) is the scenario's own persona on the present brain, its test unchanged.
// The suffixes are the market arms': the crafting scenarios' account groups (crf, crz, cm) are
// not theirs, and an account name is at most 14 characters (a suffix is one).
//
// The arm's persona names neither the recipe project nor the workshop (both have a port now,
// #1524 and #1526; their arms are workshop_arms_live_test.go's), so the new brain's crystal
// supply C and D (a workshop's) and the sale of scrolls stay off: the scenarios here need neither
// (docs/new-brain/live-craft.md).
var (
	armCraftPresent  = supplyArm{suffix: "h", persona: botclient.HunterCraftPersona}
	armCraftNewBrain = supplyArm{suffix: "n", persona: botclient.HunterCraftPersona, session: brain.Session}
)

// crafter is the persona of the clan crafter of a crafting scenario, crafterPersona on the zero
// arm: the arm's persona cut as partyPersona is (party) with the crafter's cycle, its checks a
// minute apart and without jitter, as crafterPersona has it. It plays the Support role, as
// partyPersona does; the GM sets Create Item and founds the clan, so no trainer or clan
// invitation is needed.
func (a supplyArm) crafter() func() botclient.Persona {
	if a.persona == nil {
		return crafterPersona
	}
	return func() botclient.Persona {
		p := a.party()
		p.Role = botclient.RoleSupport
		p.Crafter = botclient.CrafterPersona().Crafter
		p.Crafter.CheckEvery, p.Crafter.CheckJitter, p.Crafter.ReturnEvery = time.Minute, 0, time.Minute
		return p
	}
}

// clanCrafter is crafter accepting any player's clan invitation while clanless (D20,
// CrafterPersona), clanCrafterPersona on the zero arm.
func (a supplyArm) clanCrafter() func() botclient.Persona {
	if a.persona == nil {
		return clanCrafterPersona
	}
	return func() botclient.Persona {
		p := a.crafter()()
		p.JoinClan = botclient.CrafterPersona().JoinClan
		return p
	}
}

// clanMember is the persona of the clan member of TestLiveClanMember, memberPersona on the zero
// arm: the arm's persona in the Support role as memberPersona plays it, with the member's values
// (memberTuning), its errands and supplies tuned as the scenario has them.
func (a supplyArm) clanMember() func() botclient.Persona {
	if a.persona == nil {
		return memberPersona
	}
	return func() botclient.Persona {
		p := a.base()
		p.Role = botclient.RoleSupport
		memberTuning(&p)
		return p
	}
}
