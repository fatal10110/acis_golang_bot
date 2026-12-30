package trade

import (
	"log/slog"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// adenaID is adena's template.
const adenaID = 57

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg holds the travel map (the weights, the prices, the NPC shops' goods, the towns and
	// the recipes) and the market board's registry (nil: no board).
	Cfg *botclient.BrainConfig
	// Walker walks the customer to its crafter (ER5, errand.Player); Recorder records an
	// errand that gave up.
	Walker   *walk.Walker
	Recorder *errand.Recorder
	// Errand is the kernel's errand fact: whether an errand or a trip runs (the present
	// onErrand). Nil: none does.
	Errand func() bool
	// Shop keeps what the bot keeps rather than sell (Keeps, KeepsItem, Floor); nil is the
	// shop off, which keeps nothing.
	Shop *shop.Shop
	// WearsNext, KeepsForSet and FallsBack are gear's answers about a carried item (the piece the gear
	// errand wears next, a piece of the armor set the bot buys towards); nil: the gear off.
	WearsNext, KeepsForSet, FallsBack func(it Item) bool
	// Rand draws the session's markup of the loot prices while the store is off; nil takes the
	// lowest markup.
	Rand  *rand.Rand
	Log   *slog.Logger
	Hooks Hooks
}

// Trade is rule 2's trade and the hand-over of one bot, owned by the brain's goroutine.
type Trade struct {
	d Deps
	// tradedAt is when each partner whose request the bot accepted was last accepted.
	tradedAt map[int32]time.Time
	// markup is the session's markup of the loot prices in percent, drawn on the first price
	// while the store is off (the store keeps it otherwise); 0 until drawn.
	markup int
	hand   Run
	// board is the view of the market board while the market does not read it (Hooks.ReadBoard).
	board botclient.MarketView
	towns []botclient.Point
}

// New is the trade of the bot d describes.
func New(d Deps) *Trade {
	return &Trade{d: d, tradedAt: make(map[int32]time.Time)}
}

// Hooks are the hooks of the value, which the features above set in their own wire calls;
// nil on a nil receiver, the feature off, where there is nothing to set.
func (t *Trade) Hooks() *Hooks {
	if t == nil {
		return nil
	}
	return &t.d.Hooks
}

// on reports whether the trade can run.
func (t *Trade) on() bool { return t != nil && t.d.World != nil && t.d.Persona != nil }

// player is the approach to a player for a trade (ER5).
func (t *Trade) player() *errand.Player {
	return &errand.Player{World: t.d.World, Walker: t.d.Walker}
}

func (t *Trade) onErrand() bool { return t.d.Errand != nil && t.d.Errand() }

func (t *Trade) storeActive() bool {
	f := t.d.Hooks.StoreActive
	return f != nil && f()
}

func (t *Trade) agreedDeal(partner int32) bool {
	f := t.d.Hooks.AgreedDeal
	return f != nil && f(partner)
}

func (t *Trade) valuable(it Item) bool {
	f := t.d.Hooks.Valuable
	return f != nil && f(it)
}

func (t *Trade) valuableGoods(partner int32, rows []TradeItem) []TradeOffer {
	if f := t.d.Hooks.ValuableGoods; f != nil {
		return f(partner, rows)
	}
	return nil
}

// Rule is rule 2's trade: it answers a pending trade request, then runs the open trade,
// holding the bot still until the trade ends. It is the answer prompts' SetTrade takes.
// Off: no decision.
func (t *Trade) Rule(now time.Time) (Action, bool) {
	if !t.on() {
		return Action{}, false
	}
	w := t.d.World
	if inv := w.Prompts.Trade; inv.Pending(now) {
		return botclient.AnswerTradeAction(t.accept(inv.PartnerID, now), inv.PartnerID), true
	}
	if !w.Trade.Open() {
		return Action{}, false
	}
	return t.step(now), true
}

// accept decides a request of the player partner: declined in store mode, an opening
// included (the server forbids it), in combat, from a player out of sight, and while an
// errand is under way but for the hand-over, the fare and the crafting gift the errands
// themselves take, and a valuables round's partner with an agreed price or a round settling;
// else, unless the partner is exempt, within Every of its last accepted request (but for a
// partner with an agreed price in a valuables round) or with no goods for sale, a valuable
// counting as goods in a round.
func (t *Trade) accept(partner int32, now time.Time) bool {
	w, p, h := t.d.World, &t.d.Persona.Trade, &t.d.Hooks
	if t.storeActive() || w.Self.StoreType != 0 || w.Self.InCombat {
		return false
	}
	if o := w.Objects[partner]; o == nil || o.Kind != botclient.KindPlayer {
		return false
	}
	if t.handoverPartner(partner, now) || h.PartnerTaken != nil && h.PartnerTaken(partner, now) {
		return true
	}
	if t.onErrand() && !(h.RoundSettle != nil && h.RoundSettle()) && !t.agreedDeal(partner) {
		// A request would interrupt the errand; a valuables round's partner with an agreed
		// price is the round's own business, and a settling round waits for the requests
		// pending.
		return false
	}
	if t.claimLive(now) && !t.hand.Traded {
		// A workshop holding a hand-over claim trades with its customer only
		// (docs/crafter-market.md 7.4), an exempt partner included: its trade would make the
		// customer's one request fail.
		return false
	}
	if p.IsExempt(w, partner) {
		return true
	}
	if last, ok := t.tradedAt[partner]; ok && now.Sub(last) < p.Every && !t.agreedDeal(partner) {
		return false
	}
	rows := t.inventoryRows()
	if _, ok := t.goods(rows); ok {
		return true
	}
	return len(t.valuableGoods(partner, rows)) > 0
}

// goods is the item the bot sells in a trade: the first of rows, in their order, the
// inventory holds unequipped and not as a quest item, priced by the policy, or else loot
// its store would sell (storeLoot) at the store's price. A valuable is never offered so: a
// round sells it at its own price.
func (t *Trade) goods(rows []TradeItem) (TradeItem, bool) {
	w := t.d.World
	for _, row := range rows {
		if row.Count <= 0 || row.SubCategory == botclient.SubCategoryQuest {
			continue
		}
		it, ok := w.Inventory.Items[row.ObjectID]
		if !ok || it.Equipped || it.SubCategory == botclient.SubCategoryQuest || t.valuable(it) {
			continue
		}
		if _, priced := t.price(it); !priced {
			continue
		}
		if _, fixed := t.d.Persona.Trade.Prices[row.TemplateID]; fixed || t.storeLoot(it) {
			return row, true
		}
	}
	return TradeItem{}, false
}

// inventoryRows is the bot's inventory as trade rows, for the goods check before a trade
// opens.
func (t *Trade) inventoryRows() []TradeItem {
	items := t.d.World.Inventory.Items
	rows := make([]TradeItem, 0, len(items))
	for _, it := range items {
		rows = append(rows, TradeItem{ObjectID: it.ObjectID, TemplateID: it.TemplateID, Count: it.Count, SubCategory: it.SubCategory})
	}
	return rows
}

// step is the bot's next move in its open trade. It offers its goods, in a valuables round
// valuables first (an add a turn), confirms once the partner's adena covers their price and
// the partner stands within range, and cancels a trade that cannot settle: timed out, the
// bot in combat, an item refused, or the offers locked before the bot offered them all or
// short of the price.
func (t *Trade) step(now time.Time) Action {
	tr, p := &t.d.World.Trade, &t.d.Persona.Trade
	if c := tr.CancelAt(); !c.IsZero() {
		if now.Sub(c) >= botclient.TradeForget {
			*tr = botclient.Trade{}
		}
		return Action{}
	}
	if tr.OwnOk && tr.OtherOk {
		// Settling: SendTradeDone follows.
		return Action{}
	}
	if crafter, ok := t.handoverTrade(now); ok {
		return t.handoverStep(crafter, now)
	}
	if t.lapsed() {
		return botclient.TradeCancelAction()
	}
	if f := t.d.Hooks.Step; f != nil {
		if a, ok := f(now); ok {
			return a
		}
	}
	w := t.d.World
	exempt := p.IsExempt(w, tr.PartnerID)
	if (p.Timeout > 0 && now.Sub(tr.At) >= p.Timeout) || w.Self.InCombat || !t.receivable(exempt) {
		return botclient.TradeCancelAction()
	}
	if tr.OwnOk || tr.Confirmed() {
		return Action{}
	}
	if exempt {
		if !tr.OtherOk {
			return Action{}
		}
	} else {
		if tr.Offer() == nil {
			if tr.OtherOk {
				// The partner's confirm locked the offers before the bot's.
				return botclient.TradeCancelAction()
			}
			offer := t.valuableGoods(tr.PartnerID, tr.Offerable)
			tr.SetOffer(offer)
			tr.SetValuable(len(offer) > 0)
			if goods, ok := t.goods(tr.Offerable); !tr.Valuable() && ok {
				tr.SetOffer([]TradeOffer{botclient.NewTradeOffer(goods)})
			}
			if tr.Offer() == nil {
				return botclient.TradeCancelAction()
			}
		}
		if offer := tr.Offer(); len(tr.Own) < len(offer) {
			if tr.OtherOk {
				// The partner's confirm locked the offers before the bot offered them all.
				return botclient.TradeCancelAction()
			}
			if tr.Added() > len(tr.Own) {
				// An add waits for its TradeOwnAdd.
				return Action{}
			}
			return botclient.AddTradeItemAction(offer[tr.Added()].Row())
		}
		if !t.paid() {
			if tr.OtherOk {
				return botclient.TradeCancelAction()
			}
			return Action{}
		}
	}
	if !view.InTradeRange(w, tr.PartnerID, now) {
		return Action{}
	}
	return botclient.TradeConfirmAction()
}

// receivable reports whether the bot takes every item the partner offered: adena only from
// a partner not exempt, and from an exempt one any item while the bot's load, with the
// offer's weight when the item weights are known, is at most MaxLoad percent. An offered
// item the loaded weight table lacks is refused.
func (t *Trade) receivable(exempt bool) bool {
	s := &t.d.World.Self
	var weights map[int32]int32
	if m := t.d.Cfg.Travel; m != nil {
		weights = m.Weights()
	}
	weighs := len(weights) > 0
	limit := int64(t.d.Persona.Trade.MaxLoad) * int64(s.MaxLoad)
	load := int64(s.Load)
	for _, it := range t.d.World.Trade.Other {
		if it.TemplateID == adenaID {
			continue
		}
		if !exempt || s.MaxLoad <= 0 || int64(s.Load)*100 > limit {
			return false
		}
		if weighs {
			w, ok := weights[it.TemplateID]
			if !ok {
				return false
			}
			load += int64(w) * int64(max(it.Count, 1))
		}
	}
	return load*100 <= limit || load == int64(s.Load)
}

// price is the unit price the bot sells carried item it at in a trade: the policy's price,
// or else its store's price of that loot: the one its store's manage lists showed, else the
// one of the travel map's reference price, so its store and its trades sell at the same
// prices. An item an NPC shop sells, or the bot keeps, has no store price; one the keep
// hook keeps (Persona.Holds) has none at all.
func (t *Trade) price(it Item) (int32, bool) {
	if view.Hold(t.d.World, t.d.Persona, it).Keep {
		return 0, false
	}
	id := it.TemplateID
	if p, ok := t.d.Persona.Trade.Prices[id]; ok {
		return p, true
	}
	if f := t.d.Hooks.StorePrice; f != nil {
		if p, ok := f(id); ok {
			return p, true
		}
	}
	m := t.d.Cfg.Travel
	if m == nil || t.d.Shop.Keeps(id) {
		return 0, false
	}
	if _, shopSells := m.Cheapest()[id]; shopSells {
		return 0, false
	}
	ref, ok := m.Prices()[id]
	if !ok {
		return 0, false
	}
	p := t.lootPrice(id, ref)
	return p, p > 0
}

// lootPrice is the store's unit price of loot template id whose reference price is ref: the
// store's own while it is on, else at the session's markup, drawn once from the persona's
// Store range.
func (t *Trade) lootPrice(id, ref int32) int32 {
	if f := t.d.Hooks.LootPrice; f != nil {
		return f(id, ref)
	}
	if t.markup == 0 {
		p := &t.d.Persona.Store
		lo, hi := max(p.MinMarkup, 1), max(p.MaxMarkup, p.MinMarkup, 1)
		t.markup = lo
		if t.d.Rand != nil {
			t.markup += t.d.Rand.IntN(hi - lo + 1)
		}
	}
	return markupPrice(ref, t.markup)
}

// markupPrice is markup percent of the NPC buy-back price of reference price ref (half of
// it), under ref; 0 sells it not.
func markupPrice(ref int32, markup int) int32 {
	price := int64(ref/2) * int64(markup) / 100
	if price <= 0 || price >= int64(ref) {
		return 0
	}
	return int32(price)
}

// storeLoot reports whether the bot sells it in its store: loot, never an item an NPC shop
// sells, equipped, a quest item, augmented or an item the bot keeps or wears next, or a piece
// of the armor set it buys towards, or a valuable, or the weapon the gear errand falls back to
// (Gear.FallsBack). A bot without a travel map sells nothing. The store feature answers it
// itself; with it off the answer is the same, as the store's state is not read.
func (t *Trade) storeLoot(it Item) bool {
	if f := t.d.Hooks.StoreLoot; f != nil {
		return f(it)
	}
	m := t.d.Cfg.Travel
	if m == nil || it.Equipped || it.SubCategory == botclient.SubCategoryQuest || it.Augmentation != 0 ||
		t.d.Shop.KeepsItem(it) || t.d.WearsNext != nil && t.d.WearsNext(it) || t.valuable(it) ||
		t.d.KeepsForSet != nil && t.d.KeepsForSet(it) || t.d.FallsBack != nil && t.d.FallsBack(it) {
		return false
	}
	_, shopSells := m.Cheapest()[it.TemplateID]
	return !shopSells
}

// paid reports whether the partner's adena covers the price of the bot's offer (due).
func (t *Trade) paid() bool {
	var paid int64
	for _, it := range t.d.World.Trade.Other {
		if it.TemplateID == adenaID {
			paid += int64(it.Count)
		}
	}
	price := t.due()
	return price > 0 && paid >= price
}

// due is the price of the bot's offer: of valuables the sum of each row's unit price to the
// partner times its units offered, 0 with a row the bot did not pick; of other goods their
// trade prices.
func (t *Trade) due() int64 {
	tr := &t.d.World.Trade
	var price int64
	if tr.Valuable() {
		offer := tr.Offer()
		unit := t.d.Hooks.ValuableUnit
		for _, own := range tr.Own {
			i := slices.IndexFunc(offer, func(o TradeOffer) bool { return o.Row().ObjectID == own.ObjectID })
			if i < 0 || unit == nil {
				return 0
			}
			price += unit(tr.PartnerID, offer[i]) * int64(own.Count)
		}
		return price
	}
	for _, own := range tr.Own {
		it, ok := t.d.World.Inventory.Items[own.ObjectID]
		if !ok {
			it = Item{ObjectID: own.ObjectID, TemplateID: own.TemplateID, Count: own.Count}
		}
		unit, _ := t.price(it)
		price += int64(unit) * int64(own.Count)
	}
	return price
}

// Sent records a trade packet the bot sent at now (the sent hook tradeSent): the answer
// closes the request and stamps the partner, an add counts, a confirm and a cancel are
// recorded once, and a request goes to the round, the hand-over and the fares. Off: nothing.
func (t *Trade) Sent(a Action, now time.Time) {
	if !t.on() {
		return
	}
	tr, h := &t.d.World.Trade, &t.d.Hooks
	switch a.Kind() {
	case botclient.ActAnswerTrade:
		// The server takes the request with the first answer.
		t.d.World.Prompts.Trade = botclient.TradeInvite{}
		if a.Object() != 0 {
			for id, at := range t.tradedAt {
				if now.Sub(at) >= t.d.Persona.Trade.Every {
					delete(t.tradedAt, id)
				}
			}
			t.tradedAt[a.Object()] = now
		}
	case botclient.ActTradeAdd:
		tr.SetAdded(tr.Added() + 1)
	case botclient.ActTradeConfirm:
		tr.SetConfirmed(true)
		if tr.Valuable() {
			tr.SetSale(t.due())
		}
	case botclient.ActTradeCancel:
		tr.SetCancelAt(now)
	case botclient.ActTradeRequest:
		if h.InviteSent != nil {
			h.InviteSent(a.Object(), now)
		}
		t.handoverSent(a.Object(), now)
		if h.Sent != nil {
			h.Sent(a.Object(), now)
		}
	}
}
