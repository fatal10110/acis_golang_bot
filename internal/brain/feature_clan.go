package brain

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/clan"
	"github.com/fatal10110/acis_golang_bot/internal/brain/crafting"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// The clan member's entry (docs/new-brain.md sections 1 and 5, docs/new-brain/clan.md): the row
// "member" of the play table (it settles the visit the warehouse errand ran with the craft
// board, after that errand, and never takes the turn) and the wrap of the persona's keep hook,
// supply trip hooks and warehouse want that make the visit (clan.Wire).
//
// It sets what the packages around it read of it: crafting's ShotGrades, gear's OwnHold and
// MemberInputs (both or none), trade's MemberActive and RecipeScrolls and the shop's MemberFees.
// The hooks of the features above it (the valuables' tests, the project's clan rows) are set by
// those features in their own wire calls (peek[*clan.Clan](b, "clan").Hooks()); a nil one is
// that feature off.
func init() {
	register(featureEntry{place: "clan", feature: botclient.FeatureClanMember, tags: []string{"clan"}, wire: wireClan})
}

func wireClan(b *Brain) {
	wh, g := peek[*warehouse.Warehouse](b, "warehouse"), peek[*gear.Gear](b, "gear")
	sh, st, um := peek[*shop.Shop](b, "shop"), peek[*shots.Shots](b, "shots"), peek[*usemeter.Meter](b, "usemeter")
	// The gear the bot would wear, or keep to wear or for a set: what the member leaves in its bag.
	var wears func(it botclient.Item) bool
	if g != nil {
		wears = func(it botclient.Item) bool {
			w := g.Worn()
			return g.Upgrade(it, &w) || g.FallsBack(it) || g.KeepsForSet(it)
		}
	}
	c := valueOf(b, "clan", func() *clan.Clan {
		return clan.New(clan.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
			Running: wh.Running, Clan: wh.Clan, Keeps: sh.Keeps, Wears: wears,
			Table: st.Table, Supplies: um.Supplies, Now: b.clock.Now,
		})
	})
	c.Wire()
	b.addErrand(c.Errand())
	b.supplyRule(botclient.FeatureClanMember, "member", rule{run: c.Rule})

	if h := peek[*crafting.Crafting](b, "crafting").Hooks(); h != nil {
		h.ShotGrades = c.ShotGrades
	}
	if h := g.Hooks(); h != nil {
		h.OwnHold, h.MemberInputs = c.OwnHold, c.MemberInputs
	}
	if h := peek[*trade.Trade](b, "trade").Hooks(); h != nil {
		h.MemberActive, h.RecipeScrolls = c.MemberActive, c.RecipeScrolls
	}
	if h := sh.Hooks(); h != nil {
		h.MemberFees = c.MemberFees
	}
}
