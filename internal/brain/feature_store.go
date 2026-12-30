package brain

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/classchange"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/dyes"
	"github.com/fatal10110/acis_golang_bot/internal/brain/enchant"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/newbie"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partyrooms"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/store"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/training"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// The store's entry (docs/new-brain.md sections 1 and 5, docs/new-brain/store.md): the private
// sell store of the bot's loot. The row "store" is present for every set, as the present brain's
// is (it holds a bot the server shows in a store, and quits one on a call): the always part
// supplies it in both tables with its stop and the store's fact, which chooses the store table.
// Only a persona that names the store or the workshop (the workshop's sessions run on the
// store, `also`) has the rest: the handlers threat, storeClose and storeManageList, the sent
// hook storeSent, the errand "store", the stand-up toggle of the quit, and the hooks the
// features around the store read. The loot sell store opens only for a persona that names the
// store (Store.start).
//
// The hooks it sets are the ones of the features below it: trade's six (StoreActive,
// StorePrice, LootPrice, StoreLoot, EndSession, StoreStands), party's and partyrooms' StoreOpen
// and enchant's StoreActive. The kernel's stoodAt is the same record as the store's, so the
// walker's StoodAt hook stays unset. The buy, products and manufacture stores and the released
// valuables are the sessions' (feature_store_sessions.go).
func init() {
	register(featureEntry{place: "store", feature: botclient.FeatureStore, also: botclient.FeatureWorkshop, tags: []string{"store"}, always: alwaysStore, wire: wireStore})
}

// storeOf is the value of the place: built by the always part for every set, and found by wire.
func storeOf(b *Brain) *store.Store {
	return valueOf(b, "store", func() *store.Store { return store.New(storeDeps(b)) })
}

// storeDeps is what the store reads of the packages below it, each by peek: a package that is off
// is a nil, which the store reads as that feature off.
func storeDeps(b *Brain) store.Deps {
	var wears, keeps, falls, holds func(botclient.Item) bool
	if g := peek[*gear.Gear](b, "gear"); g != nil {
		wears, keeps, falls, holds = g.WearsNext, g.KeepsForSet, g.FallsBack, g.KeepsFallback
	}
	return store.Deps{
		World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Log: b.log, Metrics: b.metrics, Rand: b.rng,
		Shop: peek[*shop.Shop](b, "shop"), WearsNext: wears, KeepsForSet: keeps, FallsBack: falls, KeepsFallback: holds,
		Orders: peek[*orders.Orders](b, "orders"), Trade: peek[*trade.Trade](b, "trade"),
		Visits:  b.storeVisits,
		Cast:    peek[*combat.Combat](b, "combat").CastPending,
		StoodAt: b.stoodAt,
	}
}

// storeVisitNames are the errands whose visit holds the store's opening (the present tradeReady's
// shop, trip, newbie, class, dyes and train visits); the gear, warehouse, enchant and other
// errands do not.
var storeVisitNames = []string{shop.ErrandName, trip.ErrandName, newbie.ErrandName, classchange.ErrandName, dyes.ErrandName, training.ErrandName}

// storeVisits reports whether one of the six visits runs: each package's errand is its own
// Active call, held in the kernel's list when the package is on (a package off holds none).
func (b *Brain) storeVisits() bool {
	return slices.ContainsFunc(b.errands, func(e errand.Errand) bool {
		return e.Active() && slices.Contains(storeVisitNames, e.Name())
	})
}

// alwaysStore supplies the row "store" of both tables with its stop and the store's fact for
// every set.
func alwaysStore(b *Brain) {
	s := storeOf(b)
	b.supplyRule(botclient.FeatureStore, "store", rule{run: s.Rule, stop: s.Stop})
	b.supplyStoreRule(botclient.FeatureStore, "store", rule{run: s.Rule})
	b.supplyStoreFact(s.Fact())
}

func wireStore(b *Brain) {
	s := storeOf(b)
	s.Wire(b.sitStand().Action)
	b.addErrand(s.Errand())
	self := func() int32 { return b.world.Self.ObjectID }
	handleKind(b, "threat", func(e botclient.MoveToPawn, _ time.Time) {
		if e.TargetID == self() {
			s.Threat(e.ObjectID)
		}
	})
	handleKind(b, "storeClose", s.Died)
	handleKind(b, "storeManageList", func(e botclient.PrivateStoreManageListSell, _ time.Time) { s.ManageList(e) })
	b.supplySent("storeSent", store.SentKinds, s.Sent)

	if h := peek[*trade.Trade](b, "trade").Hooks(); h != nil {
		h.StoreActive, h.StorePrice, h.LootPrice, h.StoreLoot = s.Active, s.Price, s.LootPrice, s.Loot
		h.EndSession, h.StoreStands = s.EndSession, s.Stands
	}
	if h := peek[*partyrooms.Rooms](b, "partyrooms").Hooks(); h != nil {
		h.StoreOpen = s.Active
	}
	if h := peek[*party.Party](b, "party").Hooks(); h != nil {
		h.StoreOpen = s.Active
	}
	if h := peek[*enchant.Enchant](b, "enchant").Hooks(); h != nil {
		h.StoreActive = s.Active
	}
	wireStoreSessions(b, s)
}
