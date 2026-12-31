package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/buffs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/deathpenalty"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/inspect"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/servitor"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
)

// The shop feature's entry (docs/new-brain.md section 1 and section 5): the row
// "shop" of the play table, the errand "shop", the handler "shop" of the
// merchant's page, the buy and sell windows, the item list, the inventory
// update and the system message that refuses a buy, the handler "shopWarp" of
// the bot's own warp and the sent hook "shopSent" of the clicks, links and
// requests. A spellbook that arrived is the derived event BookBought, which
// training handles.
//
// It sets what the packages below read of it: loot's Keeps, the death penalty's
// Floor and shots' NextWeapon (Shop.Wire) and inspect's Shop (a visit under way:
// without it an inspect's ItemList would answer a purchase). The hooks of the
// features above the shop (gear, dyes, market, multisell, supplytrip, crafting,
// clan, valuables, project) are set by those features in their own wire calls
// (peek[*shop.Shop](b, "shop").Hooks()); a nil one is that feature off.
func init() {
	register(featureEntry{place: "shop", feature: botclient.FeatureShop, tags: []string{"shop"}, wire: wireShop})
}

func wireShop(b *Brain) {
	or := peek[*orders.Orders](b, "orders")
	s := valueOf(b, "shop", func() *shop.Shop {
		return shop.New(shop.Deps{
			World: b.world, Persona: &b.cfg.Persona, Travel: b.cfg.Travel,
			Meter: peek[*usemeter.Meter](b, "usemeter"), Shots: peek[*shots.Shots](b, "shots"),
			Deathpenalty: peek[*deathpenalty.Deathpenalty](b, "deathpenalty"),
			Buffs:        peek[*buffs.Buffs](b, "buffs"), Servitor: peek[*servitor.Servitor](b, "servitor"),
			Needs: b.needsList(), Build: func() facts.Build { return b.built },
			Visitor: b.visitor(errand.Config{
				World: b.world, Walker: b.walker(), Cfg: &b.cfg, Stand: b.sitStand().Action,
				AppearedAt: func() time.Time { return b.appearedAt },
				Following:  func() bool { return or.Following() != 0 },
			}),
			Recorder: errand.NewRecorder(b.world, b.log, b.metrics),
			Log:      b.log,
		})
	})
	s.Wire(peek[*loot.Loot](b, "loot"), peek[*deathpenalty.Deathpenalty](b, "deathpenalty"), peek[*shots.Shots](b, "shots"))
	if h := peek[*inspect.Inspect](b, "inspect").Hooks(); h != nil {
		h.Shop = s.Active
	}
	b.addErrand(s.Errand(b.clock.Now))
	b.supplyRule(botclient.FeatureShop, "shop", rule{run: s.Rule})
	b.handle("shop", func(ev any, now time.Time) {
		if m, ok := ev.(botclient.SystemMessage); ok {
			s.Refused(m.ID, now)
		}
		if s.Event(ev.(botclient.Event)) {
			b.emit(facts.BookBought{}, now)
		}
	}, botclient.NpcHtmlMessage{}, botclient.BuyList{}, botclient.SellList{}, botclient.ItemList{}, botclient.InventoryUpdate{}, botclient.SystemMessage{})
	handleKind(b, "shopWarp", func(e facts.OwnWarp, now time.Time) {
		if !e.Fast {
			s.Landed(now)
		}
	})
	b.supplySent("shopSent", []botclient.ActionKind{
		botclient.ActSelect, botclient.ActTalk, botclient.ActBypass, botclient.ActSellItem, botclient.ActBuyItem,
	}, s.Sent)
}
