package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/sevensigns"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// The Seven Signs member's entry (docs/new-brain.md section 1): rule "signs" (a
// row of the play table the karma filter skips and the stays filter keeps), the
// handlers of the priestess's page, of the multisell list pages, of the
// inventory changes (all four inventory kinds are declared, the handler reads
// the InventoryUpdate) and of the system messages that answer the priest stop's
// choices, and the sent hook of the visit's clicks, links and choices. The visit is
// an errand of the kernel's list (errandCounted and errand.Below, the owner's answers of 2026-12-24,
// #1519): it declines invitations and trades and holds a member of a player's
// party in its leader's town until it ends. The present brain counts it in none.
//
// It sets what the packages below read of it: the gatekeeper trip's dungeon gate
// (SignsEnters) and refusal (SignsRefused), and the spots' dungeon spots
// (SignsFarms). The market's read of Farms (the status's SignsEvents) is the
// market feature's, which calls the value through peek.
func init() {
	register(featureEntry{place: "sevensigns", feature: botclient.FeatureSevenSigns, tags: []string{"sevensigns"}, wire: wireSevenSigns})
}

func wireSevenSigns(b *Brain) {
	or := peek[*orders.Orders](b, "orders")
	s := valueOf(b, "sevensigns", func() *sevensigns.SevenSigns {
		return sevensigns.New(sevensigns.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
			Visitor: b.visitor(errand.Config{
				World: b.world, Walker: b.walker(), Cfg: &b.cfg, Stand: b.sitStand().Action,
				AppearedAt: func() time.Time { return b.appearedAt },
				Following:  func() bool { return or.Following() != 0 },
			}),
			Recorder: errand.NewRecorder(b.world, b.log, b.metrics), Walker: b.walker(),
			Pvp: peek[*pvp.Pvp](b, "pvp"), Shop: peek[*shop.Shop](b, "shop"),
		})
	})
	b.addErrand(s.Errand())
	b.supplyRule(botclient.FeatureSevenSigns, "signs", rule{run: s.Rule})
	handleKind(b, "signsPage", func(e botclient.NpcHtmlMessage, now time.Time) { s.Page(e, now) })
	handleKind(b, "signsList", func(e botclient.MultiSellList, _ time.Time) { s.List(e) })
	handleKind(b, "signsMessage", func(e botclient.SystemMessage, _ time.Time) { s.Message(e.ID) })
	b.handle("signsInventory", func(ev any, _ time.Time) {
		if u, ok := ev.(botclient.InventoryUpdate); ok {
			s.Inventory(u)
		}
	}, botclient.BuyList{}, botclient.SellList{}, botclient.ItemList{}, botclient.InventoryUpdate{})
	b.supplySent("signsSent", []botclient.ActionKind{
		botclient.ActSelect, botclient.ActTalk, botclient.ActBypass, botclient.ActMultiSellChoose,
	}, s.Sent)
	if h := peek[*trip.Trip](b, "trip").Hooks(); h != nil {
		h.SignsEnters, h.SignsRefused = s.Enters, s.Refused
	}
	if h := peek[*spots.Spots](b, "spots").Hooks(); h != nil {
		h.SignsFarms = s.Farms
	}
}
