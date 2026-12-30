package trade

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

func answerOf(a Action) (accept, ok bool) {
	if a.Kind() != botclient.ActAnswerTrade {
		return false, false
	}
	return a.Object() != 0, true
}

// TestAccept holds the decision on a request: what declines it, what takes it past the rest, and
// the answer of a trade whose feature above trade is off.
func TestAccept(t *testing.T) {
	exempt := func(r *rig) {
		r.persona.Trade.Exempt = func(_ *botclient.World, id int32) bool { return id == buyer }
	}
	tests := []struct {
		name  string
		items []botclient.Item
		edit  func(r *rig)
		want  bool
	}{
		{name: "goods priced by the policy", items: []botclient.Item{stack()}, want: true},
		{name: "no goods", items: []botclient.Item{potions()}},
		{name: "a stack equipped is no goods", items: []botclient.Item{func() botclient.Item { i := stack(); i.Equipped = true; return i }()}},
		{name: "a quest item is no goods", items: []botclient.Item{func() botclient.Item { i := stack(); i.SubCategory = botclient.SubCategoryQuest; return i }()}},
		{name: "in combat", items: []botclient.Item{stack()}, edit: func(r *rig) { r.world.Self.InCombat = true }},
		{name: "in store mode", items: []botclient.Item{stack()}, edit: func(r *rig) { r.world.Self.StoreType = 1 }},
		{name: "a store opening", items: []botclient.Item{stack()}, edit: func(r *rig) { r.tr.Hooks().StoreActive = func() bool { return true } }},
		{name: "partner out of sight", items: []botclient.Item{stack()}, edit: func(r *rig) { delete(r.world.Objects, buyer) }},
		{name: "an exempt partner without goods", edit: exempt, want: true},
		{name: "an exempt partner in combat", edit: func(r *rig) { exempt(r); r.world.Self.InCombat = true }},
		{
			name: "an errand under way", items: []botclient.Item{stack()},
			edit: func(r *rig) { r.tr.d.Errand = func() bool { return true } },
		},
		{
			name: "an errand under way declines an exempt partner", edit: func(r *rig) { exempt(r); r.tr.d.Errand = func() bool { return true } },
		},
		{
			name: "an errand under way, the fare's debtor", edit: func(r *rig) {
				r.tr.d.Errand = func() bool { return true }
				r.tr.Hooks().PartnerTaken = func(p int32, _ time.Time) bool { return p == buyer }
			}, want: true,
		},
		{
			name: "an errand under way, a round settling", items: []botclient.Item{stack()},
			edit: func(r *rig) {
				r.tr.d.Errand = func() bool { return true }
				r.tr.Hooks().RoundSettle = func() bool { return true }
			}, want: true,
		},
		{
			name: "an errand under way, an agreed deal", items: []botclient.Item{stack()},
			edit: func(r *rig) {
				r.tr.d.Errand = func() bool { return true }
				r.tr.Hooks().AgreedDeal = func(int32) bool { return true }
			}, want: true,
		},
		{
			name: "a valuable the round sells", items: []botclient.Item{potions()},
			edit: func(r *rig) {
				r.tr.Hooks().ValuableGoods = func(int32, []TradeItem) []TradeOffer {
					return []TradeOffer{botclient.NewTradeOffer(rowOf(potions()))}
				}
			}, want: true,
		},
		{
			name: "traded a minute ago", items: []botclient.Item{stack()},
			edit: func(r *rig) { r.tr.tradedAt[buyer] = t0 },
		},
		{
			name: "traded a minute ago, an exempt partner", edit: func(r *rig) { exempt(r); r.tr.tradedAt[buyer] = t0 }, want: true,
		},
		{
			name: "traded a minute ago, an agreed deal", items: []botclient.Item{stack()},
			edit: func(r *rig) {
				r.tr.tradedAt[buyer] = t0
				r.tr.Hooks().AgreedDeal = func(int32) bool { return true }
			}, want: true,
		},
		{
			name: "traded long ago", items: []botclient.Item{stack()},
			edit: func(r *rig) { r.tr.tradedAt[buyer] = t0.Add(-time.Hour) }, want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.items...)
			if tt.edit != nil {
				tt.edit(r)
			}
			now := t0.Add(time.Second)
			r.request(now)
			a, ok := r.tr.Rule(now)
			if got, answered := answerOf(a); !ok || !answered || got != tt.want {
				t.Errorf("answer %v (ok %v, kind %v), want accept %v", got, ok, a.Kind(), tt.want)
			}
		})
	}
}

// TestRuleHolds: a request answerable is answered, one past the server's expiry is not, and an
// open trade holds the bot.
func TestRuleHolds(t *testing.T) {
	r := newRig(t, stack())
	r.request(t0)
	if a, ok := r.tr.Rule(t0.Add(botclient.TradeRequestTimeout)); ok {
		t.Errorf("a request past its expiry was answered: %v", a.Kind())
	}
	r.open(t0, rowOf(stack()))
	if _, ok := r.tr.Rule(t0); !ok {
		t.Error("an open trade does not hold the bot")
	}
}

// TestSale runs the sale: the add, the wait for its echo, the confirm once paid and the partner is
// near, and the answer's record.
func TestSale(t *testing.T) {
	r := newRig(t, stack(), potions())
	r.request(t0)
	if a, _ := r.send(t0); a.Kind() != botclient.ActAnswerTrade || a.Object() != buyer {
		t.Fatalf("answered with %v for %d", a.Kind(), a.Object())
	}
	if r.world.Prompts.Trade.Open {
		t.Error("the request stayed open after the answer: trade's Sent closes it")
	}
	if _, ok := r.tr.tradedAt[buyer]; !ok {
		t.Error("the partner is not stamped")
	}
	now := t0.Add(time.Second)
	r.open(now, rowOf(potions()), rowOf(stack()))
	if a, _ := r.send(now); a.Kind() != botclient.ActTradeAdd {
		t.Fatalf("first move %v, want the add", a.Kind())
	}
	if a, ok := r.tr.Rule(now); !ok || a.Kind() != 0 {
		t.Errorf("the add's echo is awaited, got %v", a.Kind())
	}
	r.world.Apply(botclient.TradeOwnAdd{Item: rowOf(stack())}, now)
	if a, _ := r.tr.Rule(now); a.Kind() != 0 {
		t.Errorf("unpaid, got %v", a.Kind())
	}
	r.world.Apply(botclient.TradeOtherAdd{Item: adenaRow(int32(stackCnt * unit))}, now)
	if a, _ := r.send(now); a.Kind() != botclient.ActTradeConfirm {
		t.Fatalf("paid in range, got %v, want the confirm", a.Kind())
	}
	if a, _ := r.tr.Rule(now); a.Kind() != 0 {
		t.Errorf("the confirm goes out once, got %v", a.Kind())
	}
}

// TestSaleCancels: the trade is cancelled when it cannot settle, and forgotten when the server's
// answer is lost.
func TestSaleCancels(t *testing.T) {
	tests := []struct {
		name string
		edit func(r *rig, now time.Time)
	}{
		{"timed out", func(r *rig, _ time.Time) { r.world.Trade.At = t0.Add(-time.Hour) }},
		{"in combat", func(r *rig, _ time.Time) { r.world.Self.InCombat = true }},
		{"an item offered", func(r *rig, now time.Time) {
			r.world.Apply(botclient.TradeOtherAdd{Item: TradeItem{ObjectID: 9, TemplateID: swordID, Count: 1}}, now)
		}},
		{"the partner locked first", func(r *rig, now time.Time) { r.world.Apply(botclient.TradePressOtherOk{}, now) }},
		{"nothing sells", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, stack())
			rows := []TradeItem{rowOf(stack())}
			if tt.edit == nil {
				rows = []TradeItem{rowOf(potions())}
			}
			r.open(t0, rows...)
			if tt.edit != nil {
				tt.edit(r, t0)
			}
			if a, _ := r.send(t0); a.Kind() != botclient.ActTradeCancel {
				t.Fatalf("got %v, want the cancel", a.Kind())
			}
			if a, ok := r.send(t0.Add(time.Second)); !ok || a.Kind() != 0 {
				t.Errorf("the cancel is sent once, got %v", a.Kind())
			}
			r.send(t0.Add(botclient.TradeForget))
			if r.world.Trade.Open() {
				t.Error("the trade was not forgotten after TradeForget")
			}
		})
	}
}

// TestExempt: an exempt partner is offered nothing, and its confirm is answered in range and within
// the load the persona allows.
func TestExempt(t *testing.T) {
	r := newRig(t)
	r.persona.Trade.Exempt = func(*botclient.World, int32) bool { return true }
	r.world.Self.MaxLoad, r.world.Self.Load = 1000, 100
	r.open(t0)
	if a, _ := r.tr.Rule(t0); a.Kind() != 0 {
		t.Errorf("before the partner confirms: %v", a.Kind())
	}
	r.world.Apply(botclient.TradeOtherAdd{Item: TradeItem{ObjectID: 9, TemplateID: swordID, Count: 1}}, t0)
	r.world.Apply(botclient.TradePressOtherOk{}, t0)
	if a, _ := r.tr.Rule(t0); a.Kind() != botclient.ActTradeConfirm {
		t.Errorf("within the load: %v, want the confirm", a.Kind())
	}
	r.world.Self.Load = 600
	if a, _ := r.tr.Rule(t0); a.Kind() != botclient.ActTradeCancel {
		t.Errorf("past the load: %v, want the cancel", a.Kind())
	}
}

// TestPrice holds a carried item's price in a trade: the policy's, the store's list, the loot's
// markup of its reference price and what has none.
func TestPrice(t *testing.T) {
	tests := []struct {
		name string
		id   int32
		edit func(r *rig)
		want int32
		ok   bool
	}{
		{name: "the policy's", id: stackTmpl, want: unit, ok: true},
		{name: "loot at the session's markup", id: skinID, want: 7, ok: true},
		{name: "gear loot", id: swordID, want: 700, ok: true},
		{name: "an NPC shop sells it", id: arrowID},
		{name: "no reference price", id: 9999},
		{name: "the store's list first", id: skinID, edit: func(r *rig) {
			r.tr.Hooks().StorePrice = func(id int32) (int32, bool) { return 9, id == skinID }
		}, want: 9, ok: true},
		{name: "the store's markup", id: skinID, edit: func(r *rig) {
			r.tr.Hooks().LootPrice = func(_, ref int32) int32 { return ref * 3 }
		}, want: 30, ok: true},
		{name: "kept", id: skinID, edit: func(r *rig) {
			r.persona.Holds = func(*botclient.World, botclient.Item) botclient.Hold { return botclient.Hold{Keep: true} }
		}},
		{name: "no travel map", id: skinID, edit: func(r *rig) { r.cfg.Travel = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.persona.Store.MinMarkup, r.persona.Store.MaxMarkup = 140, 140
			if tt.edit != nil {
				tt.edit(r)
			}
			if p, ok := r.tr.price(Item{TemplateID: tt.id}); p != tt.want || ok != tt.ok {
				t.Errorf("price(%d) = %d, %v, want %d, %v", tt.id, p, ok, tt.want, tt.ok)
			}
		})
	}
}

// TestMarkupDrawnOnce: the session's markup is drawn from the persona's range on the first loot
// price and held, so a price does not move between calls.
func TestMarkupDrawnOnce(t *testing.T) {
	r := newRig(t)
	r.persona.Store.MinMarkup, r.persona.Store.MaxMarkup = 110, 190
	first := r.tr.lootPrice(swordID, 1000)
	if first < 550 || first > 950 {
		t.Fatalf("price %d outside the range's 550..950", first)
	}
	for range 20 {
		if p := r.tr.lootPrice(swordID, 1000); p != first {
			t.Fatalf("price moved: %d, then %d", first, p)
		}
	}
}

// TestStoreLoot holds the store-off answer: what the present brain's storeLoot says without
// reading the store, but for the weapon gear falls back to, which the present brain offers
// (#1685).
func TestStoreLoot(t *testing.T) {
	tests := []struct {
		name string
		it   Item
		edit func(r *rig)
		want bool
	}{
		{name: "loot", it: Item{TemplateID: skinID}, want: true},
		{name: "equipped", it: Item{TemplateID: skinID, Equipped: true}},
		{name: "quest", it: Item{TemplateID: skinID, SubCategory: botclient.SubCategoryQuest}},
		{name: "augmented", it: Item{TemplateID: skinID, Augmentation: 5}},
		{name: "a shop sells it", it: Item{TemplateID: arrowID}},
		{name: "worn next", it: Item{TemplateID: skinID}, edit: func(r *rig) { r.tr.d.WearsNext = func(Item) bool { return true } }},
		{name: "a piece of the set", it: Item{TemplateID: skinID}, edit: func(r *rig) { r.tr.d.KeepsForSet = func(Item) bool { return true } }},
		{name: "a valuable", it: Item{TemplateID: skinID}, edit: func(r *rig) { r.tr.Hooks().Valuable = func(Item) bool { return true } }},
		{name: "fallen back to", it: Item{TemplateID: skinID}, edit: func(r *rig) { r.tr.d.FallsBack = func(Item) bool { return true } }},
		{name: "no travel map", it: Item{TemplateID: skinID}, edit: func(r *rig) { r.cfg.Travel = nil }},
		{name: "the store says no", it: Item{TemplateID: skinID}, edit: func(r *rig) { r.tr.Hooks().StoreLoot = func(Item) bool { return false } }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			if tt.edit != nil {
				tt.edit(r)
			}
			if got := r.tr.storeLoot(tt.it); got != tt.want {
				t.Errorf("storeLoot = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestSent holds the records of the trade's frames: the answers' prune of the partners it
// stamped, the requests told to the features above, and a fare's trade taking the step.
func TestSent(t *testing.T) {
	r := newRig(t)
	r.persona.Trade.Every = time.Minute
	r.tr.tradedAt[1], r.tr.tradedAt[2] = t0.Add(-time.Minute), t0.Add(-time.Second)
	r.tr.Sent(botclient.AnswerTradeAction(true, buyer), t0)
	if _, stale := r.tr.tradedAt[1]; stale || len(r.tr.tradedAt) != 2 {
		t.Errorf("tradedAt = %v, want the stale partner pruned", r.tr.tradedAt)
	}
	var told []int32
	r.tr.Hooks().Sent = func(p int32, _ time.Time) { told = append(told, p) }
	r.tr.Hooks().InviteSent = func(p int32, _ time.Time) { told = append(told, -p) }
	r.tr.Sent(botclient.TradeRequestAction(buyer), t0)
	if len(told) != 2 || told[0] != -buyer || told[1] != buyer {
		t.Errorf("told %v, want the round, then the fares", told)
	}
	r.open(t0)
	r.tr.Hooks().Step = func(time.Time) (Action, bool) { return botclient.TradeConfirmAction(), true }
	if a, _ := r.tr.Rule(t0); a.Kind() != botclient.ActTradeConfirm {
		t.Errorf("a fare's step was not taken: %v", a.Kind())
	}
}
