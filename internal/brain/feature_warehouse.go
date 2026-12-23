package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// The warehouse's entry (docs/new-brain.md section 1 and section 5,
// docs/new-brain/warehouse.md): the row "warehouse" of the play table, the errand
// "warehouse" (a counted one: the status does not name it), the handler "warehouse"
// of the keeper's page, the two lists, the refusals and the inventory update, the
// handler "stashArrival" of the derived event TownArrived (the half-speed stash is
// due), and the sent hook "whSent" of the clicks, links and requests. A private
// request that ended at a keeper with no private link is told to the source it came
// from as a derived event (ProjectUnlinked, ChainUnlinked, SetFetchUnlinked), which
// the features of those sources handle.
//
// It sets what the packages below read of it: the supply trip's Stash and StashOpen,
// the status's Stash and the spots' Stored. The hooks of the features above the
// warehouse (gear, project, crafting, valuables) are set by those features in their
// own wire calls (peek[*warehouse.Warehouse](b, "warehouse").Hooks()); a nil one is
// that feature off.
func init() {
	register(featureEntry{place: "warehouse", feature: botclient.FeatureWarehouse, tags: []string{"warehouse"}, wire: wireWarehouse})
}

func wireWarehouse(b *Brain) {
	or := peek[*orders.Orders](b, "orders")
	sp, tr := peek[*spots.Spots](b, "spots"), peek[*supplytrip.SupplyTrip](b, "supplytrip")
	w := valueOf(b, "warehouse", func() *warehouse.Warehouse {
		return warehouse.New(warehouse.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
			Visitor: errand.NewVisitor(errand.Config{
				World: b.world, Walker: b.walker(), Cfg: &b.cfg, Stand: b.sitStand().Action,
				AppearedAt: func() time.Time { return b.appearedAt },
				Following:  func() bool { return or.Following() != 0 },
			}),
			Recorder: errand.NewRecorder(b.world, b.log, b.metrics), Metrics: b.metrics,
			Shop: peek[*shop.Shop](b, "shop"), Trip: tr, Spots: sp,
			Unlinked: func(s warehouse.Source, now time.Time) {
				switch s {
				case warehouse.SourceProject:
					b.emit(facts.ProjectUnlinked{}, now)
				case warehouse.SourceChain:
					b.emit(facts.ChainUnlinked{}, now)
				case warehouse.SourceSet:
					b.emit(facts.SetFetchUnlinked{}, now)
				}
			},
			Log: b.log,
		})
	})
	b.addErrand(w.Errand(b.clock.Now))
	b.supplyRule(botclient.FeatureWarehouse, "warehouse", rule{run: w.Rule})
	// The four inventory kinds are declared as the shop does: the list reads which
	// one it has, and the inventory update is the one that moves a request's rows.
	b.handle("warehouse", func(ev any, now time.Time) { w.Event(ev.(botclient.Event), now) },
		botclient.NpcHtmlMessage{}, botclient.SystemMessage{}, botclient.WarehouseDepositList{}, botclient.WarehouseWithdrawList{},
		botclient.BuyList{}, botclient.SellList{}, botclient.ItemList{}, botclient.InventoryUpdate{})
	handleKind(b, "stashArrival", func(facts.TownArrived, time.Time) { w.StashArrival() })
	b.supplySent("whSent", []botclient.ActionKind{
		botclient.ActSelect, botclient.ActTalk, botclient.ActBypass, botclient.ActWarehouseDeposit, botclient.ActWarehouseWithdraw,
	}, w.Sent)

	if h := tr.Hooks(); h != nil {
		h.Stash, h.StashOpen = w.HasStash, w.StashOpen
	}
	if h := peek[*status.Status](b, "status").Hooks(); h != nil {
		h.Stash = w.Stash
	}
	if h := sp.Hooks(); h != nil {
		h.Stored = w.Stored
	}
}
