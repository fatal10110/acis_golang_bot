package brain

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/inspect"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
)

// The multisell feature's entry (docs/new-brain.md sections 1 and 5,
// docs/new-brain/multisell.md): the shadow weapon rental and the gear exchange, two rules
// ("shadow" and "exchange", rows of the play table the karma filter skips and the stays
// filter keeps) and two errands of the kernel's list (counted ones the status does not
// name: the present onErrand and townErrandUp miss both visits, which also bears on the
// invitations the prompts feature meets, a declared difference), each with its
// handlers of the NPC's page, of the multisell list pages, of the inventory changes, of
// the system messages that answer the choices and of the bot's own teleport, and its sent
// hook of the visit's clicks, links and choices.
//
// It sets what the packages below read of it: gear's rental and exchange hooks
// (KeptOverShadow, ShadowToWear, MerchantGoal, MultisellTown, ExchangeOffer, ViaExchange,
// ExchangeRefused), the shop's (ShadowNext, ExchangeKeeps, MerchantGoal) and inspect's
// Shadow. The hooks of the features above it (the market's price, the workshop's crystal
// batch, the store's free crystals) are set by those features through
// peek[*multisell.Multisell](b, "multisell").Hooks(); a nil one is that feature off.
//
// The exchange's gear wants are registered with the layer below gear's: today's order
// inside the gear tier is exchange, gear, dyes (docs/new-brain/gear.md).
func init() {
	register(featureEntry{place: "multisell", feature: botclient.FeatureMultisell, tags: []string{"multisell"}, wire: wireMultisell})
}

func wireMultisell(b *Brain) {
	or := peek[*orders.Orders](b, "orders")
	g := peek[*gear.Gear](b, "gear")
	m := valueOf(b, "multisell", func() *multisell.Multisell {
		return multisell.New(multisell.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Clock: b.clock,
			Build: func() facts.Build { return b.built },
			Visitor: errand.NewVisitor(errand.Config{
				World: b.world, Walker: b.walker(), Cfg: &b.cfg, Stand: b.sitStand().Action,
				AppearedAt: func() time.Time { return b.appearedAt },
				Following:  func() bool { return or.Following() != 0 },
			}),
			Recorder: errand.NewRecorder(b.world, b.log, b.metrics), Walker: b.walker(),
			Gear: g, Shop: peek[*shop.Shop](b, "shop"),
			Following: func() bool { return or.Following() != 0 },
			Log:       b.log, Metrics: b.metrics,
		})
	})
	b.addErrand(m.ShadowErrand())
	b.addErrand(m.ExchangeErrand())
	b.supplyRule(botclient.FeatureMultisell, "shadow", rule{run: m.ShadowRule})
	b.supplyRule(botclient.FeatureMultisell, "exchange", rule{run: m.ExchangeRule})
	handleKind(b, "shadowPage", func(e botclient.NpcHtmlMessage, _ time.Time) { m.ShadowPage(e) })
	handleKind(b, "exchangePage", func(e botclient.NpcHtmlMessage, _ time.Time) { m.ExchangePage(e) })
	handleKind(b, "shadowList", func(e botclient.MultiSellList, _ time.Time) { m.ShadowList(e) })
	handleKind(b, "exchangeList", func(e botclient.MultiSellList, _ time.Time) { m.ExchangeList(e) })
	handleKind(b, "shadowMessage", func(e botclient.SystemMessage, _ time.Time) { m.ShadowMessage(e.ID) })
	handleKind(b, "exchangeMessage", func(e botclient.SystemMessage, _ time.Time) { m.ExchangeMessage(e.ID) })
	b.handle("shadowSeen", func(ev any, now time.Time) { m.ShadowSeen(ev, now) },
		botclient.BuyList{}, botclient.SellList{}, botclient.ItemList{}, botclient.InventoryUpdate{})
	b.handle("shadowInventory", func(ev any, _ time.Time) {
		if u, ok := ev.(botclient.InventoryUpdate); ok {
			m.ShadowInventory(u)
		}
	}, botclient.BuyList{}, botclient.SellList{}, botclient.ItemList{}, botclient.InventoryUpdate{})
	b.handle("exchangeInventory", func(ev any, _ time.Time) {
		if u, ok := ev.(botclient.InventoryUpdate); ok {
			m.ExchangeInventory(u)
		}
	}, botclient.BuyList{}, botclient.SellList{}, botclient.ItemList{}, botclient.InventoryUpdate{})
	// A teleport behind a loading screen takes the bot away from its NPC: the visit ends
	// with no shun and no rest. A correction in place (Fast) leaves it.
	handleKind(b, "shadowWarp", func(e facts.OwnWarp, _ time.Time) {
		if !e.Fast {
			m.ShadowTeleported()
		}
	})
	handleKind(b, "exchangeWarp", func(e facts.OwnWarp, _ time.Time) {
		if !e.Fast {
			m.ExchangeTeleported()
		}
	})
	visitKinds := []botclient.ActionKind{
		botclient.ActSelect, botclient.ActTalk, botclient.ActBypass, botclient.ActMultiSellChoose,
	}
	b.supplySent("shadowSent", visitKinds, m.ShadowSent)
	b.supplySent("exchangeSent", visitKinds, m.ExchangeSent)
	// The exchange's wants come before gear's: the layer below it.
	b.needsList().Add(multisellNeeds(m))

	if h := g.Hooks(); h != nil {
		h.KeptOverShadow, h.ShadowToWear = m.KeptOverShadow, m.ShadowToWear
		h.MerchantGoal, h.MultisellTown = m.MerchantGoal, m.MultisellTown
		h.ExchangeOffer = func(id int32) (gear.Offer, bool) {
			o, ok := m.OfferFor(id)
			return gear.Offer{Cost: o.Cost, Spend: o.Spend}, ok
		}
		h.ViaExchange, h.ExchangeRefused = m.Via, m.Refused
	}
	if h := peek[*shop.Shop](b, "shop").Hooks(); h != nil {
		h.ShadowNext, h.ExchangeKeeps, h.MerchantGoal = m.NextShadow, m.Keeps, m.MerchantGoal
	}
	if h := peek[*inspect.Inspect](b, "inspect").Hooks(); h != nil {
		h.Shadow = m.Inspection
	}
}

// multisellNeeds is multisell's provider of the list of needs: the gear ingredients of the
// planned exchange merchants sell (Multisell.Wants), each bought whole as an ingredient of
// the gear tier. It is registered with the layer below gear's, not through needsAdd, which
// sets the layer of the place: the explicit Layer is what holds today's order inside the
// tier (exchange, gear, dyes, docs/new-brain/shop.md).
func multisellNeeds(m *multisell.Multisell) needs.Provider {
	return needs.Provider{Feature: "multisell", Layer: slices.Index(layerOrder, "gear") - 1, Wants: m.Wants}
}
