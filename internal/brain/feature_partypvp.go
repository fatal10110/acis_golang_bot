package brain

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/buffs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partybuffer"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partypvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
)

// The party PvP's entry (docs/new-brain.md sections 1 and 5; docs/new-brain/
// partypvp.md): the rows "party buff" and "party fight" of the play table. It has no
// handler and no sent hook: the party's hits and the enemy healer come to it from
// pvp's world model through pvp's hooks, and every cast goes out through combat's
// one cast path.
//
// It sets what the packages below read of it: combat's PartyFoes (the D71
// interface), SelfHealer and Peels; pvp's PartyStrike, HealSeen, PartyFight,
// PartySleep, Sleeps and the three Forget hooks, with which pvp tells it what left
// sight. Each is nil, the feature off.
func init() {
	register(featureEntry{place: "partypvp", feature: botclient.FeaturePartyPvP, tags: []string{"partypvp"}, wire: wirePartyPvP})
}

func wirePartyPvP(b *Brain) {
	c := peek[*combat.Combat](b, "combat")
	p := peek[*pvp.Pvp](b, "pvp")
	pp := valueOf(b, "partypvp", func() *partypvp.PartyPvP {
		return partypvp.New(partypvp.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Build: func() facts.Build { return b.built },
			Combat: c, Pvp: p, Orders: peek[*orders.Orders](b, "orders"), Buffer: peek[*partybuffer.PartyBuffer](b, "partybuffer"),
			Buffs: peek[*buffs.Buffs](b, "buffs"), Walker: b.walker(), Stand: b.sitStand(),
		})
	})
	b.supplyRule(botclient.FeaturePartyPvP, "party buff", rule{run: pp.BuffRule})
	b.supplyRule(botclient.FeaturePartyPvP, "party fight", rule{run: pp.FightRule})
	if h := c.Hooks(); h != nil {
		h.PartyFoes, h.SelfHealer, h.Peels = pp, pp.SelfHealer, pp.Peels
	}
	if h := p.Hooks(); h != nil {
		h.PartyStrike, h.HealSeen, h.PartyFight, h.PartySleep, h.Sleeps = pp.Strike, pp.HealSeen, pp.PartyFight, pp.PartySleep, pp.Sleeps
		h.Forget, h.ForgetPet, h.ForgetAll = pp.Forget, pp.ForgetPet, pp.ForgetAll
	}
}
