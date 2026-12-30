package brain

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/crafting"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/rest"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// The crafting's entry (docs/new-brain.md sections 1 and 5, docs/new-brain/crafting.md): the
// rows "announce" (the queued craft order lines, ahead of the party), "recipe" (the recipe
// scrolls the bot learns) and "craft" (the clan crafter's cycle), the handlers "recipe" and
// "craft" of the server's system messages and recipe lists, "crystallize" of the answer to
// a crystallize frame, the session's start, the send hooks of the three, and the needs list's
// provider of the D-grade gear the shop errand buys to crystallize.
//
// The stop of row "craft" is the always part's: the craft board's leases and entry are given
// back whatever the persona holds (the present brain runs every row's stop), and a clan member
// that plays no crafter takes the warehouse lease too.
//
// It sets what the packages below read of it: the orders' CraftOrder, HeardCraft and HeardClan,
// the status's Crafter, the warehouse's Crafting and CrafterWant, the shop's NoteBuy and
// multisell's CrystalBatch. The hooks of the features above it (the workshop's, the clan's shot
// grades) are set by those features in their own wire calls
// (peek[*crafting.Crafting](b, "crafting").Hooks()); a nil one is that feature off.
func init() {
	register(featureEntry{place: "crafting", feature: botclient.FeatureCrafting, tags: []string{"crafting"}, always: alwaysCrafting, wire: wireCrafting})
}

// craftingOf is the value of the place: built by the always part for every set and found by
// wire.
func craftingOf(b *Brain) *crafting.Crafting {
	return valueOf(b, "crafting", func() *crafting.Crafting {
		wh, ms, sh := peek[*warehouse.Warehouse](b, "warehouse"), peek[*multisell.Multisell](b, "multisell"), peek[*shop.Shop](b, "shop")
		return crafting.New(crafting.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
			Running: wh.Running, Clan: wh.Clan, Private: wh.Private,
			Planned: ms.Planned, Refused: ms.Refused, KeepsFallback: ms.KeepsFallback,
			Floor:   func() int64 { return sh.Floor(needs.TierWorkshop) },
			Ask:     peek[*orders.Orders](b, "orders").Ask,
			Allow:   func(a botclient.Action, now time.Time) bool { return b.pace.Allow(a.Gate(), now) },
			React:   func(now time.Time) { b.wakeBy(now.Add(b.reactDelay())) },
			Between: b.between,
			Keep:    peek[*rest.Rest](b, "rest").Keep,
			Log:     b.log,
		})
	})
}

// alwaysCrafting supplies the stop of row "craft": the bot's board entry and leases are given
// back when Run ends, for a persona that does not name crafting too.
func alwaysCrafting(b *Brain) {
	b.supplyStop(botclient.FeatureCrafting, "craft", craftingOf(b).Stop)
}

func wireCrafting(b *Brain) {
	c := craftingOf(b)
	b.starts = append(b.starts, c.Start)
	b.addErrand(c.Errand())
	b.supplyRule(botclient.FeatureCrafting, "announce", rule{run: c.Announce})
	b.supplyRule(botclient.FeatureCrafting, "recipe", rule{run: c.Recipe})
	// The row has no stop of its own: alwaysCrafting supplied it.
	b.supplyRule(botclient.FeatureCrafting, "craft", rule{run: c.Craft})
	b.handle("recipe", func(ev any, now time.Time) {
		switch e := ev.(type) {
		case botclient.SystemMessage:
			c.RecipeMessage(e, now)
		case botclient.RecipeBookItemList:
			c.RecipePage(e, now)
		}
	}, botclient.SystemMessage{}, botclient.RecipeBookItemList{})
	b.handle("craft", func(ev any, now time.Time) {
		switch e := ev.(type) {
		case botclient.SystemMessage:
			c.CraftMessage(e, now)
		case botclient.RecipeItemMakeInfo:
			c.CraftMade(e, now)
		}
	}, botclient.SystemMessage{}, botclient.RecipeItemMakeInfo{})
	handleKind(b, "crystallize", c.CrystallizeMessage)
	b.supplySent("announceSent", []botclient.ActionKind{botclient.ActAnswer, botclient.ActAnnounce}, c.AnnounceSent)
	b.supplySent("learnSent", []botclient.ActionKind{botclient.ActRecipeBook, botclient.ActUseItem}, c.LearnSent)
	// Every kind: the board's lease is renewed on each frame the withdrawal's errand sends.
	b.supplySentEvery("craftSent", c.CraftSent)
	// The D-grade gear the shop errand buys to crystallize comes before the shot crafts' ore
	// (#981): the layer of the market's ore is above crafting's in the layer order, so the
	// provider takes the layer below it (docs/new-brain/shop.md).
	b.needsList().Add(craftingNeeds(c))

	if h := peek[*orders.Orders](b, "orders").Hooks(); h != nil {
		h.CraftOrder, h.HeardCraft, h.HeardClan = c.CraftOrder, c.HeardCraft, c.HeardClan
	}
	if h := peek[*status.Status](b, "status").Hooks(); h != nil {
		h.Crafter = c.Status
	}
	if h := peek[*warehouse.Warehouse](b, "warehouse").Hooks(); h != nil {
		h.Crafting, h.CrafterWant = c.Plays, c.Want
	}
	if h := peek[*shop.Shop](b, "shop").Hooks(); h != nil {
		h.NoteBuy = c.NoteBuy
	}
	if h := peek[*multisell.Multisell](b, "multisell").Hooks(); h != nil {
		h.CrystalBatch = c.CrystalExchange
	}
}

// craftingNeeds is crafting's provider of the list of needs: the D-grade gear a spawned
// merchant sells that the workshop crystallizes while it lacks Crystal D (Crafting.CrystalGearWants),
// bought as an ingredient of the workshop tier. It is registered with the layer below the
// market's, not through needsAdd, which sets the layer of the place: the explicit Layer keeps
// it ahead of the workshop's ore (docs/new-brain/shop.md).
func craftingNeeds(c *crafting.Crafting) needs.Provider {
	return needs.Provider{Feature: "crafting", Layer: slices.Index(layerOrder, "market") - 1, Wants: func() []needs.Want {
		var out []needs.Want
		for _, r := range c.CrystalGearWants() {
			out = append(out, needs.Want{Row: needs.Row{Item: r.Item, Count: r.Count}, Tier: needs.TierWorkshop, Ingredient: true})
		}
		return out
	}}
}
