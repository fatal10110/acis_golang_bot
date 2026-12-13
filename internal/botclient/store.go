package botclient

import (
	"math"
	"slices"
	"time"
	"unicode/utf16"

	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Private sell store timing and limits.
const (
	// storeReplyTimeout is how long an opening waits for the manage list
	// after RequestPrivateStoreManageSell, and for the UserInfo showing
	// the store open after SetPrivateStoreListSell. The server refuses a
	// seated or standing-up player, a busy one and a dead one without a
	// word (network/privatestore.go tryOpenStore), and closes the store on
	// a list it refuses, mostly without one (setSellStoreList).
	storeReplyTimeout = 5 * time.Second
	// storeStandSettle is how long after its stand-up the bot waits before
	// it opens: the server refuses a player still standing up, for its
	// sitStandDelay of 2.5 s (player/character_state.go).
	storeStandSettle = 3 * time.Second
	// storeTitleMax is the longest store title in UTF-16 units: the server
	// drops a longer one silently (privatestore.MaxMessageLength).
	storeTitleMax = 29
)

// Store types of UserInfo and CharInfo (privatestore.OperateType): the
// sell, buy and manufacture stores open for business, and the buy store
// and the workshop being set up.
const (
	storeTypeSell              = 1
	storeTypeBuy               = 3
	storeTypeBuyManage         = 4
	storeTypeManufacture       = 5
	storeTypeManufactureManage = 6
	storeTypePackageSell       = 8
)

// StorePolicy is how a merchant bot sells its loot in a private sell store
// (rule "store"). Every value is a configurable default (D6); the store
// registry (BrainConfig.Stores) holds the process-wide limits.
type StorePolicy struct {
	// Budget is the adena the bot's store sales of loot may bring in per
	// session; a store lists no more loot than what is left of it. 0 lists
	// no loot: a store opens then only for released valuables
	// (docs/valuables/release.md), under the valuables budget.
	Budget int64
	// Title is the store title; empty, or longer than storeTitleMax UTF-16
	// units, sends none.
	Title string
	// MinMarkup and MaxMarkup bound the store price in percent of the NPC
	// buy-back price (half the item's reference price); each session
	// draws one markup between them, so its store and its trades sell at
	// the same prices. MaxMarkup is under 200, which keeps the price under
	// the reference price an NPC shop sells at.
	MinMarkup, MaxMarkup int
	// MaxRows is the most rows a store lists: the server closes a store
	// listing more than its owner's PrivateSellStoreLimit (4 for every race
	// but dwarves by default, plus a stat).
	MaxRows int
	// Retry is how long after a store closed, or an opening failed, the
	// bot opens no other.
	Retry time.Duration
	// SessionMin and SessionMax bound a store session: each opening draws
	// a deadline between them, at which its store quits and the bot stands
	// up (ruleStore). A SessionMax of 0 sets no deadline: the store stays
	// open until it closes, an attack or a call. A loot store that reaches
	// its deadline reprices its unsold rows and opens no other before the
	// bot left town and came back (expireStore, #945); the merchant preset
	// sets 15 to 30 minutes.
	SessionMin, SessionMax time.Duration
}

// defaultStorePolicy prices loot at 1.2 to 1.5 times the NPC buy-back
// price (docs/plan.md, merchant persona) and opens no store: a merchant
// sets a Budget.
func defaultStorePolicy() StorePolicy {
	return StorePolicy{Title: "Loot for sale", MinMarkup: 120, MaxMarkup: 150, MaxRows: 4, Retry: 5 * time.Minute}
}

// listedRow is a row a sell list carried: its item and enchant, and the
// units of its object carried when it went out.
type listedRow struct {
	row     storeRow
	item    int32
	enchant uint16
	atList  int64
}

// listedValuable is a released valuable's row of a store list, its ledger
// entry and the units its object held when listed (a stack may list part
// of them).
type listedValuable struct {
	row    storeRow
	key    valuableKey
	atList int64
}

// storeKind is what a private store session does: sell, buy or craft
// (docs/crafter-market.md "Store generalization (CM4)").
type storeKind uint8

const (
	storeSell storeKind = iota
	storeBuy
	storeManufacture
)

// label is the kind's label of the market counters
// (botmetrics.Bot.MarketStoreSession).
func (k storeKind) label() string {
	switch k {
	case storeBuy:
		return botmetrics.StoreKindBuy
	case storeManufacture:
		return botmetrics.StoreKindManufacture
	}
	return botmetrics.StoreKindSell
}

// storeKindSpec is what one store kind sends and the store types it
// expects. Each packet is one frame through the frame pacer, sent once per
// step: every step waits for its answer or storeReplyTimeout, and a failed
// opening waits StorePolicy.Retry (docs/crafter-market.md section 8).
type storeKindSpec struct {
	// manage asks for the manage list that starts an opening.
	manage func() []byte
	// title is the title packet, nil to send none.
	title func(b *Brain) []byte
	// list is the list packet, nil with nothing to list.
	list func(b *Brain) []byte
	// quit takes the store, or an opening's manage state, down.
	quit func() []byte
	// open are the store types UserInfo shows once the store is open.
	open []uint8
}

// storeKinds is what each store kind sends and expects. The buy store, and
// the sell store of a workshop's products, carry the workshop's title. The workshop's manage asks for the dwarven
// book page (action 37); manufactureManage picks the common one (action 51)
// for a bot with no dwarven recipe.
var storeKinds = [storeManufacture + 1]storeKindSpec{
	storeSell: {
		manage: botwire.EncodeRequestPrivateStoreManageSell,
		title: func(b *Brain) []byte {
			t := b.persona.Store.Title
			if b.store.products {
				t = b.persona.Workshop.Title
			}
			if t != "" && storeTitleFits(t) {
				return botwire.EncodeSetPrivateStoreMsgSell(t)
			}
			return nil
		},
		list: func(b *Brain) []byte {
			rows := b.storeRows
			if b.store.products {
				rows = b.productRows
			}
			if rows := rows(); len(rows) > 0 {
				return botwire.EncodeSetPrivateStoreListSell(false, rows)
			}
			return nil
		},
		quit: botwire.EncodeRequestPrivateStoreQuitSell,
		open: []uint8{storeTypeSell, storeTypePackageSell},
	},
	storeBuy: {
		manage: botwire.EncodeRequestPrivateStoreManageBuy,
		title: func(b *Brain) []byte {
			if t := b.persona.Workshop.Title; t != "" && storeTitleFits(t) {
				return botwire.EncodeSetPrivateStoreMsgBuy(t)
			}
			return nil
		},
		list: func(b *Brain) []byte {
			if rows := b.buyListRows(); len(rows) > 0 {
				return botwire.EncodeSetPrivateStoreListBuy(rows)
			}
			return nil
		},
		quit: botwire.EncodeRequestPrivateStoreQuitBuy,
		open: []uint8{storeTypeBuy},
	},
	storeManufacture: {
		manage: func() []byte { return botwire.EncodeRequestActionUse(botwire.ActionDwarvenManufacture) },
		title: func(b *Brain) []byte {
			if t := b.persona.Workshop.Title; t != "" && storeTitleFits(t) {
				return botwire.EncodeRequestRecipeShopMessageSet(t)
			}
			return nil
		},
		list: func(b *Brain) []byte {
			if rows := b.workshopRows(); len(rows) > 0 {
				return botwire.EncodeRequestRecipeShopListSet(rows)
			}
			return nil
		},
		quit: botwire.EncodeRequestRecipeShopManageQuit,
		open: []uint8{storeTypeManufacture},
	},
}

// storeStep is where an opening or an open store stands.
type storeStep uint8

const (
	// storeIdle: no store, no opening under way.
	storeIdle storeStep = iota
	// storeAskManage waits for the manage list.
	storeAskManage
	// storeManage has the manage list; the title goes out next.
	storeManage
	// storeTitled sent the title; the list goes out next.
	storeTitled
	// storeListed waits for the UserInfo showing the store open.
	storeListed
	// storeOpen is open for business.
	storeOpen
	// storeQuit takes a failed opening's manage state down: the server
	// refuses every later opening from it.
	storeQuit
	// storeStand ends a session quit for an attack or its deadline: once
	// the server shows the store closed, the bot stands up, then the
	// place goes back (standFromStore).
	storeStand
)

// storeState is the bot's private store (rule "store"). It is owned by
// the brain goroutine.
type storeState struct {
	// kind is the kind of the session, its row of storeKinds.
	kind storeKind
	step storeStep
	// waitUntil is when an answer the step waits for is given up on.
	waitUntil time.Time
	// candidates are the manage list's candidates of the opening.
	candidates []StoreItem
	// claim is the store registry's claim, held while claimed.
	claim   int
	claimed bool
	// adenaAtOpen is the adena carried when the list went out; sold is the
	// adena the session's stores brought in (StorePolicy.Budget), and
	// productsSold what its stores of products did (WorkshopPolicy.Budget).
	adenaAtOpen, sold, productsSold int64
	// bought and spent are the units the session's buy stores took in and
	// the adena they cost (countSold), for the panel.
	bought, spent int64
	// markup is the session's markup in percent, drawn at its first
	// opening.
	markup int
	// prices are the unit prices of the loot templates the store sells,
	// from the manage lists; trades sell at them too.
	prices map[int32]int32
	// unsold are the loot templates the last stores that reached their
	// deadline listed and sold none of, with their lowered markup
	// (expireStore); they outlive the sessions, as markup and prices do.
	unsold map[int32]unsoldLoot
	// awayFromTown holds the next loot store after one that reached its
	// deadline until the bot stood out of every store town (startStore):
	// it goes farming and opens again on its next town visit.
	awayFromTown bool
	// valuables are the released valuable rows the last list carried, by
	// entry: their sales count in the valuables budget (countSold).
	valuables []listedValuable
	// listed are every row the last list carried, for the market board
	// (publishListing).
	listed []listedRow
	// nextAt is when the bot may start the next opening; stoodAt is its
	// last stand-up.
	nextAt, stoodAt time.Time
	// deadline is when the session quits, zero for none
	// (StorePolicy.SessionMax).
	deadline time.Time
	// threat is a monster or a flagged player walking up to the bot during
	// the session (storeThreat); stand has the quit under way end in
	// storeStand.
	threat, stand bool
	// craft is a workshop session's state (storeManufacture).
	craft manufactureSession
	// buy is a buy store session's state (storeBuy).
	buy buySession
	// products marks a workshop's sell store session of its products, the
	// session selector's sell kind (startProducts), apart from the
	// merchant's of its loot; productMarkup is its markup in percent, drawn
	// when its list goes out (productRows).
	products      bool
	productMarkup int
}

// active reports whether an opening is under way or the store is open:
// store mode, whatever the server shows yet.
func (st *storeState) active() bool { return st.step != storeIdle }

// ruleStore is the bot's store session: it opens a private store of its
// kind (storeKinds; the merchant's sell store of its loot) where the bot
// stands, then holds the bot seated in it until it closes. It also holds a
// bot the server shows in a store it did not open. A bot told to follow or
// assist another player leaves its store. An attack (storeAttacked) or the
// session's deadline quits the store and stands the bot up, then hands the
// bot back to the play rules, which fight back or escape as usual; so does
// a workshop idling with too little MP (workshopIdle), and a buy store
// whose shortfall an InventoryUpdate shows met (buyInventory).
func (b *Brain) ruleStore(now time.Time) (Action, bool) {
	st, s := &b.store, &b.world.Self
	kind := &storeKinds[st.kind]
	if b.called() {
		b.leaveStore(now)
	}
	if st.step != storeStand {
		expired := st.pastDeadline(now)
		if expired {
			b.expireStore()
		}
		if b.storeAttacked(now) || expired || b.workshopIdle(now) {
			b.endSession()
		}
	}
	switch st.step {
	case storeIdle:
		if s.StoreType != 0 {
			return Action{}, true
		}
		if b.handoverHolds(now) {
			// A hand-over claim keeps the workshop out of any store.
			return Action{}, false
		}
		return b.startStore(now)
	case storeAskManage:
		if now.After(st.waitUntil) {
			st.step = storeQuit
		}
	case storeManage:
		if p := kind.title(b); p != nil {
			return Action{kind: actStoreTitle, payload: p}, true
		}
		st.step = storeTitled
		return b.ruleStore(now)
	case storeTitled:
		p := kind.list(b)
		if p == nil {
			st.step = storeQuit
			return b.ruleStore(now)
		}
		return Action{kind: actStoreList, payload: p}, true
	case storeListed:
		switch {
		case slices.Contains(kind.open, s.StoreType):
			st.step = storeOpen
			b.metrics.MarketStoreSession(st.kind.label())
			b.publishListing(now)
		case now.After(st.waitUntil):
			st.step = storeQuit
		}
	case storeOpen:
		if s.StoreType == 0 {
			// Sold out, or closed by a teleport: the bot stays seated.
			b.closeStore(now)
		} else {
			b.publishListing(now)
		}
	case storeStand:
		return b.standFromStore(now)
	}
	if st.step == storeQuit {
		return Action{kind: actStoreQuit, payload: kind.quit()}, true
	}
	return Action{}, true
}

// storeAttacked reports whether the bot is under attack at now: in combat,
// hit recently, or walked up to by a monster or a flagged player during the
// session (storeThreat).
func (b *Brain) storeAttacked(now time.Time) bool {
	w := b.world
	if b.store.threat || w.Self.InCombat {
		return true
	}
	for id := range w.Attackers {
		if w.attacking(id, now) {
			return true
		}
	}
	return false
}

// storeThreat notes creature id walking up to the bot (MoveToPawn) while a
// store session runs or the server shows a store: a monster, or a player
// with a PvP flag or karma, is an attack coming. A customer walks up to a
// store too, so nobody else counts.
func (b *Brain) storeThreat(id int32) {
	if !b.store.active() && b.world.Self.StoreType == 0 {
		return
	}
	o := b.world.Objects[id]
	switch {
	case o == nil:
	case o.Kind == KindNPC && o.Attackable && !o.Summon, o.Kind == KindPlayer && (o.PvPFlag != 0 || o.Karma > 0):
		b.store.threat = true
	}
}

// pastDeadline reports whether the session's deadline passed at now.
func (st *storeState) pastDeadline(now time.Time) bool {
	return !st.deadline.IsZero() && !now.Before(st.deadline)
}

// endSession ends the store session for an attack or its deadline: an
// opening under way, an open store and a store the server shows that the
// bot did not open quit, counting what they sold, and the bot then stands
// up (storeStand) before the place goes back. A store that closed already
// only stands. The server leaves the owner seated after a quit
// (privatestore.go quitPrivateStore).
func (b *Brain) endSession() {
	st, s := &b.store, &b.world.Self
	switch {
	case st.step == storeIdle && s.StoreType == 0:
		return
	case st.step == storeOpen && s.StoreType == 0:
		b.countSold()
		st.step = storeStand
		return
	case st.step != storeQuit:
		b.countSold()
		st.step = storeQuit
	}
	st.stand = true
}

// standFromStore is the session's last step after its quit: it waits up
// to storeReplyTimeout for the server to show the store closed, stands the
// bot up (one toggle per toggleSettle), and then ends the session, which
// gives the place back; the next decision runs the play rules.
func (b *Brain) standFromStore(now time.Time) (Action, bool) {
	st, s := &b.store, &b.world.Self
	switch {
	case s.StoreType != 0 && now.Before(st.waitUntil):
		return Action{}, true
	case s.StoreType == 0 && s.Sitting:
		return b.toggle(now), true
	}
	b.endStore(now)
	return Action{}, false
}

// storeDeadline draws the deadline of a session starting at now between
// StorePolicy.SessionMin and SessionMax, zero for none.
func (b *Brain) storeDeadline(now time.Time) time.Time {
	p := &b.persona.Store
	if p.SessionMax <= 0 {
		return time.Time{}
	}
	d := p.SessionMin
	if p.SessionMax > p.SessionMin {
		d += time.Duration(b.rng.Int64N(int64(p.SessionMax-p.SessionMin) + 1))
	}
	return now.Add(d)
}

// startStore starts an opening when the bot may open a store: a workshop,
// buy store or products sell store session the town spell picked
// (startManufacture, startBuy, startProducts), else a merchant
// (StorePolicy.Budget) with budget left and loot with a store price
// (storeSells), in a town of the store registry with room for it, alive,
// out of combat and PvP flag, not casting, not trading, still, and on no
// errand.
func (b *Brain) startStore(now time.Time) (Action, bool) {
	switch b.store.kind {
	case storeManufacture:
		return b.startManufacture(now)
	case storeBuy:
		return b.startBuy(now)
	}
	if b.store.products {
		return b.startProducts(now)
	}
	if st := &b.store; st.awayFromTown {
		if _, in := b.cfg.Stores.town(b.world.Self.Position(now)); !in {
			st.awayFromTown = false
		}
	}
	if !b.persona.has(FeatureStore) || !b.storeReady(now) {
		b.releaseStore()
		return Action{}, false
	}
	return b.openStore(now, storeSell)
}

// openStore opens a store of kind k at now on a place of the store
// registry, the town's workshop place for the workshop and the sell store
// of its products: a seated bot stands up first and waits for the stand to
// end.
func (b *Brain) openStore(now time.Time, k storeKind) (Action, bool) {
	workshop := k == storeManufacture || b.store.products
	s := &b.world.Self
	at := s.Position(now)
	if !b.store.claimed && !b.cfg.Stores.hasRoom(at, workshop) {
		return Action{}, false
	}
	if s.Sitting {
		return b.toggle(now), true
	}
	if now.Sub(b.store.stoodAt) < storeStandSettle {
		return Action{}, true
	}
	if !b.store.claimed {
		id, ok := b.cfg.Stores.claim(at, workshop)
		if !ok {
			return Action{}, false
		}
		b.store.claim, b.store.claimed = id, true
	}
	b.store.kind = k
	if k == storeManufacture {
		return Action{kind: actStoreManage, payload: b.manufactureManage()}, true
	}
	return Action{kind: actStoreManage, payload: storeKinds[k].manage()}, true
}

// storeReady reports whether the bot may start an opening at now: no
// reopen wait nor town visit wait (awayFromTown), tradeReady, loot it sells with the store budget left or a
// released valuable with the valuables budget left
// (docs/valuables/release.md "Release to the store"), and neither its own
// trade request awaiting an answer (ownTradeRequest) nor a pending
// valuables round or release withdrawal holding the store (storeHeld).
func (b *Brain) storeReady(now time.Time) bool {
	if now.Before(b.store.nextAt) || b.store.awayFromTown || !b.tradeReady(now) {
		return false
	}
	loot, valuables := b.persona.Store.Budget > b.store.sold, b.valuablesLeft() > 0
	for _, it := range b.world.Inventory.Items {
		if b.releasedValuable(it) && valuables || loot && b.storeLoot(it) && b.storeSells(it) {
			return !b.ownTradeRequest(now) && !b.storeHeld(now)
		}
	}
	return false
}

// tradeReady holds the state checks a store opening and the valuables
// errands share (docs/valuables/round.md "Start"): a registry and travel
// map, alive, out of combat and PvP flag, not casting, still, no trade
// prompt or window, no shop, trip, newbie, class, dyes or train visit, and
// not called away.
func (b *Brain) tradeReady(now time.Time) bool {
	s, w := &b.world.Self, b.world
	if b.cfg.Stores == nil || b.cfg.Travel == nil {
		return false
	}
	if s.Dead || s.InCombat || s.PvPFlag != 0 || s.Casting(now) || !b.castAt.IsZero() || s.Moving(now) {
		return false
	}
	if w.Prompts.Trade.Pending(now) || w.Trade.Open() {
		return false
	}
	if b.shop.v.active() || b.trip.v.active() || b.newbie.v.active() || b.class.v.active() || b.dyes.v.active() || b.train.npc != 0 {
		return false
	}
	return !b.called()
}

// storeSells reports whether the bot's store sells it: a released valuable
// (releasedValuable), or loot (storeLoot) the store has not given up to
// the NPC shop errand (handedOff) with a store price, the one its store's
// manage lists showed, else the one of the travel map's reference price
// (lootPrice), the test storeRows applies. An opening with no such item lists
// nothing: its manage list and title go out for no store.
func (b *Brain) storeSells(it Item) bool {
	if b.releasedValuable(it) {
		return true
	}
	if !b.storeLoot(it) || b.store.handedOff(it.TemplateID) {
		return false
	}
	if _, ok := b.store.prices[it.TemplateID]; ok {
		return true
	}
	ref, ok := b.cfg.Travel.prices[it.TemplateID]
	return ok && b.lootPrice(it.TemplateID, ref) > 0
}

// called reports whether the bot follows or assists another player (a GM
// order or its party leader): it stays with that player, and a seated store
// would leave it behind.
func (b *Brain) called() bool {
	f := b.followed()
	return (f != 0 && f != b.world.Self.ObjectID) || b.assisted() != 0
}

// leaveStore takes the store down at now for a bot called away (called):
// an opening under way or an open store quits, counting what it sold, and
// so does a store the server shows that the bot did not open, once Retry
// after the last quit. The server leaves the bot seated
// (privatestore.go quitPrivateStore); once it shows the store closed, the
// follow and assist rules stand the bot up and take over. A store that
// closed already ends in ruleStore without a quit, and a session already
// quit for an attack or its deadline (storeStand) finishes standing up.
func (b *Brain) leaveStore(now time.Time) {
	st, s := &b.store, &b.world.Self
	switch {
	case st.step == storeQuit, st.step == storeStand, st.step == storeOpen && s.StoreType == 0:
	case st.step != storeIdle:
		b.countSold()
		st.step = storeQuit
	case s.StoreType != 0 && !now.Before(st.nextAt):
		st.step = storeQuit
	}
}

// storeLoot reports whether the bot sells it in its store: loot, never an
// item an NPC shop sells (the travel map's buylists), equipped, a quest
// item, adena, augmented or an item the bot keeps (keepsItem: its
// supplies, Persona.Potions, Shots, Shop.Keep and Restock, the wielded
// bow's arrows, wanted spellbooks, what the keep hook keeps) or wears next
// (the gear errand), or a piece of the armor set it buys towards
// (keepsForSet), or a valuable (Brain.valuable). A bot without a travel
// map sells nothing.
func (b *Brain) storeLoot(it Item) bool {
	if b.cfg.Travel == nil || it.Equipped || it.SubCategory == subCategoryQuest || it.Augmentation != 0 || b.keepsItem(it) || b.wearsNext(it) || b.valuable(it) {
		return false
	}
	if w := b.worn(); b.keepsForSet(it, &w) {
		return false
	}
	_, shopSells := b.cfg.Travel.cheapest[it.TemplateID]
	return !shopSells
}

// storePrice is the store's unit price of loot template whose reference
// price is ref: the session's markup on the NPC buy-back price (half the
// reference price, serverpackets/shop_trade.go), under the reference
// price; 0 sells it not.
func (b *Brain) storePrice(ref int32) int32 {
	st, p := &b.store, &b.persona.Store
	if st.markup == 0 {
		lo, hi := max(p.MinMarkup, 1), max(p.MaxMarkup, p.MinMarkup, 1)
		st.markup = lo + b.rng.IntN(hi-lo+1)
	}
	return markupPrice(ref, st.markup)
}

// markupPrice is markup percent of the NPC buy-back price of reference
// price ref (half of it), under ref; 0 sells it not.
func markupPrice(ref int32, markup int) int32 {
	price := int64(ref/2) * int64(markup) / 100
	if price <= 0 || price >= int64(ref) {
		return 0
	}
	return int32(price)
}

// storeRows is the list of the opening, at most MaxRows and, with the
// adena carried, within the largest int32 the server takes (privatestore
// FillSell): first the released valuables (valuableStoreRows), kept in
// the store's valuables for countSold; then the candidates that are loot
// not handed off to the NPC shop errand (handedOff), priced (lootPrice of
// the reference price the manage list shows, kept in the store's prices),
// within the store budget left.
func (b *Brain) storeRows() []storeRow {
	st, p := &b.store, &b.persona.Store
	left := p.Budget - st.sold
	var adena int64
	if it, ok := b.world.Inventory.ByTemplate(adenaID); ok {
		adena = int64(it.Count)
	}
	room := math.MaxInt32 - adena
	rows := b.valuableStoreRows(&room)
	for _, c := range st.candidates {
		if len(rows) >= p.MaxRows {
			break
		}
		it, ok := b.world.Inventory.Items[c.ObjectID]
		if !ok || !b.storeLoot(it) || st.handedOff(c.TemplateID) {
			continue
		}
		if _, ok := st.prices[c.TemplateID]; !ok {
			if st.prices == nil {
				st.prices = make(map[int32]int32)
			}
			if price := b.lootPrice(c.TemplateID, c.ReferencePrice); price > 0 {
				st.prices[c.TemplateID] = price
			}
		}
		price := int64(st.prices[c.TemplateID])
		if price <= 0 {
			continue
		}
		n := min(int64(c.Count), left/price, room/price)
		if n < 1 {
			continue
		}
		rows = append(rows, storeRow{Object: c.ObjectID, Count: int32(n), Price: int32(price)})
		left -= n * price
		room -= n * price
	}
	b.setListed(rows)
	return rows
}

// setListed keeps the sell list's rows in the store's listed, for the
// market board (publishListing).
func (b *Brain) setListed(rows []storeRow) {
	st := &b.store
	st.listed = st.listed[:0]
	for _, r := range rows {
		it := b.world.Inventory.Items[r.Object]
		st.listed = append(st.listed, listedRow{row: r, item: it.TemplateID, enchant: it.Enchant, atList: int64(it.Count)})
	}
}

// publishListing sets the open store's listing on the market board at now
// (docs/crafter-market.md section 6): each row the list carried with the
// units it has left, its object's units at listing less still carried
// taken off the row's; a workshop's recipes with its craft level and max
// MP. ruleStore calls it on the opening and on each
// decision of the open store, so each sale shows; an unchanged listing
// moves nothing. The place's release drops it (releaseStore).
func (b *Brain) publishListing(now time.Time) {
	st, s := &b.store, &b.world.Self
	if !st.claimed {
		return
	}
	l := marketListing{kind: st.kind, owner: s.ObjectID, name: s.Name}
	for _, r := range st.listed {
		var kept int64
		if it, ok := b.world.Inventory.Items[r.row.Object]; ok {
			kept = int64(it.Count)
		}
		if left := int64(r.row.Count) - min(int64(r.row.Count), max(r.atList-kept, 0)); left > 0 {
			l.sell = append(l.sell, marketSellRow{item: r.item, enchant: r.enchant, count: int32(left), price: r.row.Price})
		}
	}
	if b.workshops() {
		// Every listing of a workshop names its Create Item level: a
		// scroll sale reads it (postScrollSale, #903).
		l.createItem = b.craftLevel(true)
	}
	switch st.kind {
	case storeManufacture:
		l.craft, l.createItem, l.maxMP = st.craft.rows, b.craftLevel(st.craft.dwarven), s.MaxMP
	case storeBuy:
		l.buy = b.buyMarketRows()
	}
	b.cfg.Stores.publish(st.claim, l, now)
}

// valuableStoreRows are the released valuables' rows of the opening
// (docs/valuables/release.md "Valuables budget (D34)"): by score, each
// candidate of a released entry the bot carries at the entry's floor, a
// row's units at most ceil(left / floor) of the valuables budget left, the
// listed value then taken off left and off room; at most MaxRows, none
// once left is spent. It keeps them in the store's valuables.
func (b *Brain) valuableStoreRows(room *int64) []storeRow {
	st := &b.store
	st.valuables = nil
	if !b.persona.Valuables.Enabled || b.cfg.Travel == nil {
		return nil
	}
	left := b.valuablesLeft()
	var rows []storeRow
	for _, k := range b.valuablesByScore(func(e *valuableEntry) bool { return e.released && e.carried > 0 }) {
		floor := b.valuableFloor(k)
		for _, c := range st.candidates {
			if left <= 0 || len(rows) >= b.persona.Store.MaxRows {
				return rows
			}
			it, ok := b.world.Inventory.Items[c.ObjectID]
			if !ok || it.TemplateID != k.template || it.Enchant != k.enchant || !b.releasedValuable(it) || floor <= 0 {
				continue
			}
			n := min(int64(c.Count), ceilDiv(left, floor), *room/floor)
			if n < 1 {
				continue
			}
			r := storeRow{Object: c.ObjectID, Count: int32(n), Price: int32(floor)}
			rows = append(rows, r)
			st.valuables = append(st.valuables, listedValuable{row: r, key: k, atList: int64(it.Count)})
			left -= n * floor
			*room -= n * floor
		}
	}
	return rows
}

// releasedValuable reports whether carried item it is a valuable of a
// released entry (docs/valuables/ledger.md "Released entries"), which the
// store sells.
func (b *Brain) releasedValuable(it Item) bool {
	if !b.persona.Valuables.Enabled || b.cfg.Travel == nil || b.cfg.valuables == nil {
		return false
	}
	return b.cfg.valuables.released(valuableKey{template: it.TemplateID, enchant: it.Enchant}) && b.valuable(it)
}

// storeListed reports the price at which the open store lists entry k, a
// released valuable with units left of its row.
func (b *Brain) storeListed(k valuableKey) (int64, bool) {
	st := &b.store
	if st.step != storeOpen {
		return 0, false
	}
	for _, l := range st.valuables {
		if it, ok := b.world.Inventory.Items[l.row.Object]; ok && l.key == k && it.Count > 0 {
			return int64(l.row.Price), true
		}
	}
	return 0, false
}

// storeManageList takes the manage list the opening asked for; storeRows
// prices its loot once the title went out, as an item the server just gave
// can show in the list before the InventoryUpdate that brings it. One
// arriving after the list went out is the server refusing a row
// (FillSell): the opening is taken down.
func (b *Brain) storeManageList(e PrivateStoreManageListSell) {
	st := &b.store
	if e.OwnerID != b.world.Self.ObjectID || st.kind != storeSell {
		return
	}
	switch st.step {
	case storeAskManage:
		st.candidates, st.step = sellCandidates(e), storeManage
	case storeTitled, storeListed:
		st.step = storeQuit
	}
}

// sellCandidates is what an opening may list: the manage list's
// candidates and the rows the server kept listed from the last session.
// The server keeps a sell store's list after it closes and leaves a listed
// unit out of the candidates (privatestore.ItemsToSell, RefreshSell), and a
// new list replaces the kept one (FillSell lists on the emptied list), so
// a listed row is a candidate again: a listed item the candidates hold
// too (a stack listed in part) counts its listed units; any other is
// added, its reference price in its price field as a candidate's.
func sellCandidates(e PrivateStoreManageListSell) []StoreItem {
	if len(e.Listed) == 0 {
		return e.Candidates
	}
	out := slices.Clone(e.Candidates)
	for _, l := range e.Listed {
		if l.Count < 1 {
			continue
		}
		if i := slices.IndexFunc(out, func(c StoreItem) bool { return c.ObjectID == l.ObjectID }); i >= 0 {
			out[i].Count += l.Count
			continue
		}
		l.Price = l.ReferencePrice
		out = append(out, l)
	}
	return out
}

// storeSent moves the store on once action a went out at now.
func (b *Brain) storeSent(a Action, now time.Time) {
	st := &b.store
	switch a.kind {
	case actStoreManage:
		st.step, st.waitUntil = storeAskManage, now.Add(storeReplyTimeout)
		st.threat, st.deadline = false, b.storeDeadline(now)
		if st.kind != storeSell || st.products {
			st.deadline = b.workshopDeadline(st.deadline)
		}
	case actStoreTitle:
		st.step = storeTitled
	case actStoreList:
		st.step, st.waitUntil = storeListed, now.Add(storeReplyTimeout)
		st.craft.lastOrder, st.adenaAtOpen = now, 0
		if it, ok := b.world.Inventory.ByTemplate(adenaID); ok {
			st.adenaAtOpen = int64(it.Count)
		}
	case actStoreQuit:
		// A bot standing with no store shown, an opening's, has nothing to
		// stand from: its session ends with the quit.
		if s := &b.world.Self; st.stand && (s.Sitting || s.StoreType != 0) {
			st.step, st.waitUntil = storeStand, now.Add(storeReplyTimeout)
			return
		}
		b.endStore(now)
	}
}

// closeStore ends a store that closed at now, counting what it sold.
func (b *Brain) closeStore(now time.Time) {
	b.countSold()
	b.endStore(now)
}

// countSold adds what an open or listed store brought in to the session's
// sales, split between the budgets (docs/valuables/release.md "Valuables
// budget (D34)"): the units each listed valuable row sold (its object's
// units at listing less still carried, at most the row's) times its price
// to the valuables budget, the rest to the store's, or to the workshop's
// for a store of products (WorkshopPolicy.Budget). Each valuable row that
// sold units counts one store sale (botmetrics.ViaStore). A workshop's
// adena gained is its fees; a buy store sells nothing but counts the units
// it bought (countBought). Each listed row that
// sold units counts one market store sell (botmetrics.Bot.MarketStoreSell).
func (b *Brain) countSold() {
	st := &b.store
	if st.kind == storeBuy {
		b.countBought()
		return
	}
	if st.kind == storeManufacture {
		if it, ok := b.world.Inventory.ByTemplate(adenaID); ok && (st.step == storeOpen || st.step == storeListed) {
			st.craft.fees += max(int64(it.Count)-st.adenaAtOpen, 0)
		}
		return
	}
	if st.step == storeOpen || st.step == storeListed {
		if it, ok := b.world.Inventory.ByTemplate(adenaID); ok {
			gained := max(int64(it.Count)-st.adenaAtOpen, 0)
			var valuables int64
			rows := 0
			for _, l := range st.valuables {
				var kept int64
				if it, ok := b.world.Inventory.Items[l.row.Object]; ok {
					kept = int64(it.Count)
				}
				if sold := min(int64(l.row.Count), max(l.atList-kept, 0)); sold > 0 {
					valuables += sold * int64(l.row.Price)
					rows++
				}
			}
			for _, l := range st.listed {
				var kept int64
				if it, ok := b.world.Inventory.Items[l.row.Object]; ok {
					kept = int64(it.Count)
				}
				if l.atList > kept {
					b.metrics.MarketStoreSell()
				}
			}
			valuables = min(valuables, gained)
			b.valuablesSold += valuables
			for ; valuables > 0 && rows > 0; rows-- {
				b.metrics.ValuablesSold(botmetrics.ViaStore)
			}
			if st.products {
				st.productsSold += gained - valuables
			} else {
				st.sold += gained - valuables
			}
		}
	}
	st.valuables = nil
}

// countBought adds the units an open or listed buy store took in to the
// session's buys: each listed row's template carried over the units
// carried when the list went out, at most the row's count, at the row's
// price. It counts the session once: its rows are spent.
func (b *Brain) countBought() {
	st := &b.store
	if st.step == storeOpen || st.step == storeListed {
		for _, l := range st.buy.rows {
			n := int64(l.row.Count - l.wanted(b.carriedLoose(l.row.TemplateID)))
			st.bought += n
			st.spent += n * int64(l.row.Price)
		}
	}
	st.buy.rows = nil
}

// endStore ends the opening or the store: the registry claim goes back,
// the next opening is the merchant's sell kind unless the town spell picks
// another, and no other opening starts before Retry.
func (b *Brain) endStore(now time.Time) {
	st := &b.store
	b.releaseStore()
	st.step, st.candidates, st.waitUntil, st.valuables, st.listed = storeIdle, nil, time.Time{}, nil, nil
	st.deadline, st.threat, st.stand, st.kind = time.Time{}, false, false, storeSell
	st.craft.end()
	st.buy = buySession{}
	st.products, st.productMarkup = false, 0
	st.nextAt = now.Add(b.persona.Store.Retry)
}

// releaseStore gives back the store registry's claim, which drops the
// store's listing from the market board.
func (b *Brain) releaseStore() {
	st := &b.store
	if st.claimed {
		b.cfg.Stores.release(st.claim)
		st.claim, st.claimed = 0, false
	}
}

// leaveMarket is the store rule's stop hook: when Run ends the store
// place goes back (releaseStore), and the bot leaves the market board with
// its listings, demand and hand-overs (StoreRegistry.leave).
func (b *Brain) leaveMarket() {
	b.releaseStore()
	if m, id := b.cfg.Market, b.world.Self.ObjectID; m != nil && id != 0 {
		m.leave(id)
	}
	b.demand = customerDemand{}
}

// storeTitleFits reports whether title is short enough for a store title.
func storeTitleFits(title string) bool {
	return len(utf16.Encode([]rune(title))) <= storeTitleMax
}
