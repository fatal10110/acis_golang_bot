package store

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// start starts an opening when the bot may open a store: a workshop, buy store or products sell
// store session the town spell picked (Hooks.Start), else a merchant (StorePolicy.Budget) with
// budget left and loot with a store price (sells), in a town of the store registry with room for
// it, alive, out of combat and PvP flag, not casting, not trading, still, and on no errand.
func (s *Store) start(now time.Time) (Action, bool) {
	if s.kind != Sell || s.products {
		if f := s.d.Hooks.Start; f != nil {
			return f(now)
		}
		return Action{}, false
	}
	if s.awayFromTown {
		if _, in := s.d.Cfg.Stores.Town(s.d.World.Self.Position(now)); !in {
			s.awayFromTown = false
		}
	}
	if !s.d.Persona.Has(botclient.FeatureStore) || !s.ready(now) {
		s.release()
		return Action{}, false
	}
	return s.Open(now, Sell)
}

// Open opens a store of kind k at now on a place of the store registry, the town's workshop place
// for the workshop and the sell store of its products: a seated bot stands up first and waits for
// the stand to end. The other kinds' Hooks.Start call it. Off: no decision.
func (s *Store) Open(now time.Time, k Kind) (Action, bool) {
	if !s.on() {
		return Action{}, false
	}
	workshop := k == Manufacture || s.products
	self := &s.d.World.Self
	at := self.Position(now)
	if !s.claimed && !s.d.Cfg.Stores.HasRoom(at, workshop) {
		return Action{}, false
	}
	if self.Sitting {
		if s.stand == nil {
			return Action{}, false
		}
		return s.stand(now), true
	}
	if now.Sub(s.stoodAt()) < StandSettle {
		return Action{}, true
	}
	if !s.claimed {
		id, ok := s.d.Cfg.Stores.Claim(at, workshop)
		if !ok {
			return Action{}, false
		}
		s.claim, s.claimed = id, true
	}
	s.kind = k
	return action(botclient.ActStoreManage, s.packets().Manage()), true
}

func (s *Store) stoodAt() time.Time {
	if s.d.StoodAt == nil {
		return time.Time{}
	}
	return s.d.StoodAt()
}

// ready reports whether the bot may start an opening at now: no reopen wait nor town visit wait
// (awayFromTown), tradeReady, loot it sells with the store budget left or a released valuable
// with the valuables budget left (docs/valuables/release.md "Release to the store"), and neither
// its own trade request awaiting an answer nor a pending valuables round or release withdrawal
// holding the store (Hooks.Held).
func (s *Store) ready(now time.Time) bool {
	if now.Before(s.nextAt) || s.awayFromTown || !s.tradeReady(now) {
		return false
	}
	loot, valuables := s.d.Persona.Store.Budget > s.sold, s.valuablesLeft() > 0
	for _, it := range s.d.World.Inventory.Items {
		if s.released(it) && valuables || loot && s.Loot(it) && s.sells(it) {
			f := s.d.Hooks.Held
			return f == nil || !f(now)
		}
	}
	return false
}

func (s *Store) valuablesLeft() int64 {
	if f := s.d.Hooks.ValuablesLeft; f != nil {
		return f()
	}
	return 0
}

func (s *Store) released(it Item) bool {
	f := s.d.Hooks.Released
	return f != nil && f(it)
}

func (s *Store) valuable(it Item) bool {
	f := s.d.Hooks.Valuable
	return f != nil && f(it)
}

// tradeReady holds the state checks a store opening and the valuables errands share
// (docs/valuables/round.md "Start"): a registry and travel map, alive, out of combat and PvP
// flag, not casting, still, no trade prompt or window, none of the shop, trip, newbie, class,
// dyes and train visits under way (Deps.Visits), and not called away.
func (s *Store) tradeReady(now time.Time) bool {
	self, w := &s.d.World.Self, s.d.World
	if s.d.Cfg.Stores == nil || s.d.Cfg.Travel == nil {
		return false
	}
	if self.Dead || self.InCombat || self.PvPFlag != 0 || self.Casting(now) || self.Moving(now) || s.d.Cast != nil && s.d.Cast(now) {
		return false
	}
	if w.Prompts.Trade.Pending(now) || w.Trade.Open() {
		return false
	}
	if s.d.Visits != nil && s.d.Visits() {
		return false
	}
	return !s.called()
}

// TradeReady is tradeReady for the valuables errands, which share the opening's state checks. Off: false.
func (s *Store) TradeReady(now time.Time) bool { return s.on() && s.tradeReady(now) }

// sells reports whether the bot's store sells it: a released valuable, or loot (Loot) the store
// has not given up to the NPC shop errand (handedOff) with a store price, the one its store's
// manage lists showed, else the one of the travel map's reference price (lootPrice), the test rows
// applies. An opening with no such item lists nothing: its manage list and title go out for no
// store.
func (s *Store) sells(it Item) bool {
	if s.released(it) {
		return true
	}
	if !s.Loot(it) || s.handedOff(it.TemplateID) {
		return false
	}
	if _, ok := s.prices[it.TemplateID]; ok {
		return true
	}
	ref, ok := s.d.Cfg.Travel.Prices()[it.TemplateID]
	return ok && s.LootPrice(it.TemplateID, ref) > 0
}

// Loot reports whether the bot sells it in its store: loot, never an item an NPC shop sells (the
// travel map's buylists), equipped, a quest item, adena, augmented or an item the bot keeps (the
// shop's keep) or wears next (the gear errand), or a piece of the armor set it buys towards, or
// a valuable, or the weapon the gear errand falls back to (Gear.FallsBack). A bot without a
// travel map sells nothing. Off: false.
func (s *Store) Loot(it Item) bool {
	if !s.on() {
		return false
	}
	m := s.d.Cfg.Travel
	if m == nil || it.Equipped || it.SubCategory == botclient.SubCategoryQuest || it.Augmentation != 0 ||
		s.d.Shop.KeepsItem(it) || s.d.WearsNext != nil && s.d.WearsNext(it) || s.valuable(it) ||
		s.d.KeepsForSet != nil && s.d.KeepsForSet(it) || s.d.FallsBack != nil && s.d.FallsBack(it) {
		return false
	}
	_, shopSells := m.Cheapest()[it.TemplateID]
	return !shopSells
}

// Price is the unit price the store's list holds for template id, which trades sell at too
// (trade's StorePrice). Off: none.
func (s *Store) Price(id int32) (int32, bool) {
	if !s.on() {
		return 0, false
	}
	p, ok := s.prices[id]
	return p, ok
}

// Markup is the store's unit price of loot template whose reference price is ref: the session's
// markup on the NPC buy-back price (half the reference price, serverpackets/shop_trade.go), under
// the reference price; 0 sells it not. It is the valuables' floor (the present storePrice); a loot
// template the store listed unsold has its own price, LootPrice. Off: 0.
func (s *Store) Markup(ref int32) int32 {
	if !s.on() {
		return 0
	}
	p := &s.d.Persona.Store
	if s.markup == 0 {
		lo, hi := max(p.MinMarkup, 1), max(p.MaxMarkup, p.MinMarkup, 1)
		s.markup = lo
		if s.d.Rand != nil {
			s.markup += s.d.Rand.IntN(hi - lo + 1)
		}
	}
	return markupPrice(ref, s.markup)
}

// markupPrice is markup percent of the NPC buy-back price of reference price ref (half of it),
// under ref; 0 sells it not.
func markupPrice(ref int32, markup int) int32 {
	price := int64(ref/2) * int64(markup) / 100
	if price <= 0 || price >= int64(ref) {
		return 0
	}
	return int32(price)
}
