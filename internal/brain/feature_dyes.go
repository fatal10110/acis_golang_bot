package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/dyes"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
)

// The dyes' entry (docs/new-brain.md sections 1 and 5, docs/new-brain/dyes.md): rule
// "dyes" (a row of the play table the karma filter skips and the stays filter keeps), the
// handlers of the Symbol Maker's page, of the draw window, of the HennaInfo that answers a
// draw or a removal, of the inventory changes that settle it, of the system messages that
// refuse one and of the bot's own teleport (dyesWarp), the sent hook of the visit's clicks,
// the Draw link and the requests, and the visit as a named town errand of the kernel's
// list.
//
// It registers the symbols' dyes as wants of the gear tier on the kernel's list of needs
// (needsAdd: the layer of dyes, after gear's), and sets the one hook of a package below it
// that is its own: the shop's PlannedDye, which keeps the dyes of the symbols drawn next
// out of the junk. The party reads the visit through the errand the kernel holds; the
// package has no Hooks, as nothing above it asks it.
func init() {
	register(featureEntry{place: "dyes", feature: botclient.FeatureDyes, tags: []string{"dyes"}, wire: wireDyes})
}

func wireDyes(b *Brain) {
	or := peek[*orders.Orders](b, "orders")
	sh := peek[*shop.Shop](b, "shop")
	d := valueOf(b, "dyes", func() *dyes.Dyes {
		return dyes.New(dyes.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Build: func() facts.Build { return b.built },
			Visitor: errand.NewVisitor(errand.Config{
				World: b.world, Walker: b.walker(), Cfg: &b.cfg, Stand: b.sitStand().Action,
				AppearedAt: func() time.Time { return b.appearedAt },
				Following:  func() bool { return or.Following() != 0 },
			}),
			Recorder: errand.NewRecorder(b.world, b.log, b.metrics),
			Shop:     sh, Gear: peek[*gear.Gear](b, "gear"), Log: b.log,
		})
	})
	b.addErrand(d.Errand())
	b.supplyRule(botclient.FeatureDyes, "dyes", rule{run: d.Rule})
	handleKind(b, "dyePage", func(e botclient.NpcHtmlMessage, _ time.Time) { d.Page(e) })
	handleKind(b, "dyeList", func(e botclient.HennaEquipList, _ time.Time) { d.List(e) })
	handleKind(b, "dyeAnswered", func(_ botclient.HennaInfo, _ time.Time) { d.Answered() })
	handleKind(b, "dyeRefused", func(e botclient.SystemMessage, now time.Time) { d.Refused(e.ID, now) })
	b.handle("dyeSettled", func(any, time.Time) { d.Settled() },
		botclient.BuyList{}, botclient.SellList{}, botclient.ItemList{}, botclient.InventoryUpdate{})
	// A teleport behind a loading screen takes the bot away from its maker: the visit ends
	// with no shun and no rest. A correction in place (Fast) leaves it.
	handleKind(b, "dyesWarp", func(e facts.OwnWarp, _ time.Time) {
		if !e.Fast {
			d.Teleported()
		}
	})
	b.supplySent("dyesSent", []botclient.ActionKind{
		botclient.ActSelect, botclient.ActTalk, botclient.ActBypass, botclient.ActHennaEquip, botclient.ActHennaUnequip,
	}, d.Sent)
	// The dyes come after gear's wants: the layer of the place, as today's order is.
	b.needsAdd("dyes", needs.Provider{Wants: d.Wants})
	if h := sh.Hooks(); h != nil {
		h.PlannedDye = d.PlannedDye
	}
}
