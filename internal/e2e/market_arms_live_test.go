package e2e

import (
	"sync"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// The arms of the market scenarios (#1163): the hunter at the market
// (botclient.HunterMarketPersona) on the present brain and on the new one, the same persona and
// the same steps and assertions on both, so a difference between the two is the brain's; the
// zero arm (armPresent) is the scenario's own persona on the present brain, its test unchanged.
// The suffixes are the town and party arms': a market scenario's account groups are not theirs
// (the trade's, which they share, takes the group tdm), and an account name is at most 14
// characters (a suffix is one).
//
// A scenario plays the arm in the role of the bot the new brain plays today: a customer, a
// buyer, a carried or carrying member, a trading hunter. The roles that need the workshop, the
// recipe project, the scroll sale or the bot's own store (the workshop, the scavenger that sells
// a scroll) stay the zero arm's, on the present brain, until those ports land (docs/e2e-live.md).
var (
	armMarketPresent  = supplyArm{suffix: "h", persona: botclient.HunterMarketPersona}
	armMarketNewBrain = supplyArm{suffix: "n", persona: botclient.HunterMarketPersona, session: brain.Session}
)

// openGroundStore keeps the store-buy scenario's three arms apart: a seller's store opens on
// openGround, out of sight of any merchant, and a buyer buys at any store in sight, so another
// arm's seller would be one it buys from.
var openGroundStore sync.Mutex

// customer is the persona of a customer of the market (customerPersona over the arm's base
// persona, no idle drift): DefaultPersona's on the zero arm, as the scenarios had it. The arm's
// is the hunter at the market, not partyPersona's cut (a customer wears what it buys, so its
// gear errand stays), with the supplies, the trainers, the Newbie buffs and the class change
// customerPersona drops.
func (a supplyArm) customer() func() botclient.Persona {
	return func() botclient.Persona {
		p := a.base()
		p.IdleChance = 0
		customerPersona(&p)
		return p
	}
}

// demandCustomer is the persona of the demand scenario's customer: a customer of the market
// (customer) with a Soulshot stock of one craft's batch (demandShots) and the default refill share
// back: its Saber's D shots, which no merchant sells, are a supply its market errand buys at a
// sell store (supplyTargets: the stock's Max; refills: none at a 0 Refill), and a demand piece on
// the board (demandShots). Persona defaults (D6), not safety limits.
func (a supplyArm) demandCustomer() func() botclient.Persona {
	return func() botclient.Persona {
		p := a.customer()()
		p.Shop.Soulshots = botclient.ShotStock{Min: demandShots, Max: demandShots}
		p.Supply.Refill = botclient.DefaultPersona().Supply.Refill
		return p
	}
}

// demandHealer is the persona of the demand party's healer: demandHealerPersona on the zero arm,
// else the arm's member persona (the Support role: a Damage role does not learn Heal) with no
// errands.
func (a supplyArm) demandHealer() func() botclient.Persona {
	if a.persona == nil {
		return demandHealerPersona
	}
	return func() botclient.Persona {
		p := a.member()()
		errandsOff(&p)
		return p
	}
}
