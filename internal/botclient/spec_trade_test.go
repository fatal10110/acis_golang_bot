package botclient_test

// The trade's specs (docs/new-brain.md section 2, package trade, rule
// prompt): a bot that sells what it carries to the player who asks, seen from
// outside. The second party is scripted: the specs feed the events the server
// sends for it (its request, the trade window, its rows, its confirm) and
// assert the frames the bot answers with and the rule that wrote them.
//
// The server's rules the specs hold the bot to (network/trade.go,
// request/book.go): a request is answerable for 15 s, a first confirm beyond
// 150 units of the partner cancels the whole trade (the bot confirms within
// 120), and nothing can be added once either side confirmed (the server
// refuses the add and keeps the trade open).

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The trade specs' cast: the buyer the specs script, the stack the bot sells
// at tradeUnit adena a unit, and the other item it carries.
const (
	tradeBuyer  int32 = 0x10000091
	tradeObj    int32 = 0x30000041
	tradeTmpl   int32 = 1864
	tradeCount  int32 = 10
	tradeUnit   int32 = 50
	tradeOther  int32 = 0x30000042
	tradePotion int32 = 1060
	tradeGift   int32 = 0x30000043
	tradeAdena  int32 = 0x30000044
	tradeRule         = "prompt"
)

// tradePrice is what the stack costs: the whole stack at tradeUnit.
const tradePrice = int64(tradeCount) * int64(tradeUnit)

var (
	tradeStack = botclient.Item{ObjectID: tradeObj, TemplateID: tradeTmpl, Count: tradeCount, Category: 4, SubCategory: 5}
	tradePots  = botclient.Item{ObjectID: tradeOther, TemplateID: tradePotion, Count: 3, Category: 4, SubCategory: 5}
	// tradeRows is the window's list of what the bot may offer: the potion
	// first, which no price covers, then the stack.
	tradeRows = []botclient.TradeItem{
		{ObjectID: tradeOther, TemplateID: tradePotion, Count: 3, SubCategory: 5},
		{ObjectID: tradeObj, TemplateID: tradeTmpl, Count: tradeCount, SubCategory: 5},
	}
	tradeOwn   = botclient.TradeItem{ObjectID: tradeObj, TemplateID: tradeTmpl, Count: tradeCount, SubCategory: 5}
	tradeBlade = botclient.TradeItem{ObjectID: tradeGift, TemplateID: 1, Count: 1}
	tradeAsk   = botclient.SendTradeRequest{SenderID: tradeBuyer}
)

// tradeAdenaRow is a row of count adena the buyer adds.
func tradeAdenaRow(count int32) botclient.TradeItem {
	return botclient.TradeItem{ObjectID: tradeAdena, TemplateID: 57, Count: count}
}

// tradeSeen is the buyer in sight y units north of the bot.
func tradeSeen(y int32) botclient.CharInfo {
	return botclient.CharInfo{ObjectID: tradeBuyer, Name: "buyer", Pos: botclient.Point{Y: y}, RunSpeed: 100, Running: true}
}

// tradeConfig is specConfig selling the stack at tradeUnit a unit.
func tradeConfig() botclient.BrainConfig {
	cfg := specConfig()
	cfg.Persona.Trade.Prices = map[int32]int32{tradeTmpl: tradeUnit}
	return cfg
}

// tradeExemptConfig is tradeConfig with the buyer exempt, and nothing priced.
func tradeExemptConfig() botclient.BrainConfig {
	cfg := specConfig()
	cfg.Persona.Trade.Exempt = func(_ *botclient.World, id int32) bool { return id == tradeBuyer }
	return cfg
}

// tradeSeller enters the bot with its goods and the buyer in sight y units
// away.
func tradeSeller(t *testing.T, cfg botclient.BrainConfig, y int32, items ...botclient.Item) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0), botclient.ItemList{Items: items}, tradeSeen(y))
	return s
}

// tradeAnswer is the bot's answer to the buyer's request: its rule and whether
// it accepts.
func (s *spec) tradeAnswer() (string, bool) {
	s.t.Helper()
	s.feed(tradeAsk)
	rule, p := s.next(10 * time.Second)
	a, ok := p.(botwire.ClientAnswerTradeRequest)
	if !ok {
		s.t.Fatalf("next frame = %#v, want the answer to the request", p)
	}
	return rule, a.Accept
}

// accepts fails the spec unless the bot accepts the buyer's request.
func (s *spec) accepts() {
	s.t.Helper()
	if rule, ok := s.tradeAnswer(); rule != tradeRule || !ok {
		s.t.Fatalf("answer = rule %q accept %v, want prompt accepting", rule, ok)
	}
}

// declines fails the spec unless the bot declines the buyer's request.
func (s *spec) declines() {
	s.t.Helper()
	if rule, ok := s.tradeAnswer(); rule != tradeRule || ok {
		s.t.Fatalf("answer = rule %q accept %v, want prompt declining", rule, ok)
	}
}

// opensTrade is the server's TradeStart for the buyer, listing rows.
func (s *spec) opensTrade(rows ...botclient.TradeItem) {
	s.t.Helper()
	s.feed(botclient.TradeStart{PartnerID: tradeBuyer, Items: rows})
}

// offers plays the bot's offer of the stack: its one add, the server's echo.
func (s *spec) offers() {
	s.t.Helper()
	s.want(10*time.Second, tradeRule, botwire.ClientAddTradeItem{ObjectID: tradeObj, Count: tradeCount})
	s.feed(botclient.TradeOwnAdd{Item: tradeOwn})
}

// tradeQuiet fails the spec when the bot writes a frame within d.
func (s *spec) tradeQuiet(d time.Duration) {
	s.t.Helper()
	if got := s.framesFor(d); len(got) != 0 {
		s.t.Fatalf("frames %#v in %s, want none", got, d)
	}
}

// wantsCancel fails the spec unless the bot cancels the trade within the
// bound.
func (s *spec) wantsCancel(within time.Duration) {
	s.t.Helper()
	s.want(within, tradeRule, botwire.ClientTradeDone{})
}

// Features: trade.
//
// A bot sells its priced stack to the player who asks: it accepts the
// request, offers the stack whole (not the potion no price covers), waits for
// the buyer's adena to cover the price, confirms once, and holds the same
// buyer to Every before the next sale.
func TestSpecTradeSale(t *testing.T) {
	s := tradeSeller(t, tradeConfig(), 100, tradePots, tradeStack)
	s.accepts()
	s.opensTrade(tradeRows...)
	s.want(10*time.Second, tradeRule, botwire.ClientAddTradeItem{ObjectID: tradeObj, Count: tradeCount})
	s.tradeQuiet(5 * time.Second) // one add, then the echo
	s.feed(botclient.TradeOwnAdd{Item: tradeOwn})
	s.tradeQuiet(5 * time.Second)
	s.feed(botclient.TradeOtherAdd{Item: tradeAdenaRow(int32(tradePrice) - 1)})
	s.tradeQuiet(5 * time.Second) // one adena short
	s.feed(botclient.TradeOtherAdd{Item: tradeAdenaRow(1)})
	s.want(10*time.Second, tradeRule, botwire.ClientTradeDone{Confirm: true})
	s.tradeQuiet(5 * time.Second) // the confirm goes once
	s.feed(botclient.TradePressOwnOk{}, botclient.TradePressOtherOk{})
	s.tradeQuiet(5 * time.Second) // settling: the server's SendTradeDone comes
	s.feed(botclient.SendTradeDone{Success: true})

	s.declines() // the same buyer again, within Every
	s.framesFor(time.Minute)
	s.accepts()
}

// Features: trade.
//
// A buyer's request is answered by what the bot can sell and by where it
// stands: declined with no priced stack, with the stack worn or a quest
// item, with the buyer out of sight, in a fight and in store mode.
func TestSpecTradeAnswers(t *testing.T) {
	worn, quest := tradeStack, tradeStack
	worn.Equipped, quest.SubCategory = true, 3
	asleep := me(0, 20, 0)
	asleep.StoreType = 1
	for _, tt := range []struct {
		name   string
		cfg    botclient.BrainConfig
		items  []botclient.Item
		self   botclient.UserInfo
		unseen bool
		pre    []botclient.Event
		accept bool
	}{
		{name: "priced goods", cfg: tradeConfig(), items: []botclient.Item{tradeStack}, accept: true},
		{name: "priced goods among others", cfg: tradeConfig(), items: []botclient.Item{tradePots, tradeStack}, accept: true},
		{name: "nothing priced", cfg: specConfig(), items: []botclient.Item{tradeStack}},
		{name: "no goods", cfg: tradeConfig()},
		{name: "equipped goods", cfg: tradeConfig(), items: []botclient.Item{worn}},
		{name: "quest goods", cfg: tradeConfig(), items: []botclient.Item{quest}},
		{name: "partner out of sight", cfg: tradeConfig(), items: []botclient.Item{tradeStack}, unseen: true},
		{name: "in combat", cfg: tradeConfig(), items: []botclient.Item{tradeStack}, pre: []botclient.Event{botclient.AutoAttackStart{ObjectID: selfID}}},
		{name: "in store mode", cfg: tradeConfig(), items: []botclient.Item{tradeStack}, self: asleep},
		{name: "exempt partner with nothing to sell", cfg: tradeExemptConfig(), accept: true},
		{name: "exempt partner in a fight", cfg: tradeExemptConfig(), pre: []botclient.Event{botclient.AutoAttackStart{ObjectID: selfID}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSpec(t, tt.cfg)
			self := tt.self
			if self.ObjectID == 0 {
				self = me(0, 20, 0)
			}
			burst := []botclient.Event{self, botclient.ItemList{Items: tt.items}}
			if !tt.unseen {
				burst = append(burst, tradeSeen(100))
			}
			s.enter(burst...)
			s.feed(tt.pre...)
			if tt.accept {
				s.accepts()
			} else {
				s.declines()
			}
		})
	}
}

// Features: trade.
//
// The bot confirms only with the buyer within 120 units, 3D, of it (the
// server cancels the trade at a first confirm past 150): a buyer past that
// gets no confirm, and the confirm comes once the buyer stands in range.
func TestSpecTradeRange(t *testing.T) {
	for _, tt := range []struct {
		name string
		at   botclient.Point
		near bool
	}{
		{"at the margin", botclient.Point{Y: 120}, true},
		{"beyond the margin", botclient.Point{Y: 121}, false},
		{"above the bot", botclient.Point{Y: 100, Z: 100}, false},
		{"beside the bot at its height", botclient.Point{Y: 80, Z: 80}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSpec(t, tradeConfig())
			s.enter(me(0, 20, 0), botclient.ItemList{Items: []botclient.Item{tradeStack}},
				botclient.CharInfo{ObjectID: tradeBuyer, Name: "buyer", Pos: tt.at, RunSpeed: 100, Running: true})
			s.accepts()
			s.opensTrade(tradeRows...)
			s.offers()
			s.feed(botclient.TradeOtherAdd{Item: tradeAdenaRow(int32(tradePrice))})
			if !tt.near {
				s.tradeQuiet(30 * time.Second)
				s.feed(botclient.TeleportToLocation{ObjectID: tradeBuyer, Pos: botclient.Point{Y: 100}})
			}
			s.want(10*time.Second, tradeRule, botwire.ClientTradeDone{Confirm: true})
		})
	}
}

// Features: trade.
//
// A buyer out of sight at the confirm waits too: the bot never confirms a
// trade whose partner it cannot place.
func TestSpecTradeRangeOutOfSight(t *testing.T) {
	s := tradeSeller(t, tradeConfig(), 100, tradeStack)
	s.accepts()
	s.opensTrade(tradeRows...)
	s.offers()
	s.feed(botclient.DeleteObject{ObjectID: tradeBuyer}, botclient.TradeOtherAdd{Item: tradeAdenaRow(int32(tradePrice))})
	s.tradeQuiet(30 * time.Second)
	s.feed(tradeSeen(100))
	s.want(10*time.Second, tradeRule, botwire.ClientTradeDone{Confirm: true})
}

// Features: trade.
//
// A trade that cannot settle is cancelled, by the rule that holds the bot in
// it: the goods gone, the offers locked before the bot offered or before the
// adena covers the price, an item from a buyer that is not exempt, a fight.
func TestSpecTradeCancels(t *testing.T) {
	for _, tt := range []struct {
		name string
		play func(s *spec)
	}{
		{"goods gone before the window", func(s *spec) {
			s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: tradeStack}}})
			s.opensTrade(tradeRows...)
		}},
		{"offers locked before the bot's add", func(s *spec) {
			s.opensTrade(tradeRows...)
			s.feed(botclient.TradePressOtherOk{})
		}},
		{"confirm short of the price", func(s *spec) {
			s.opensTrade(tradeRows...)
			s.offers()
			s.feed(botclient.TradeOtherAdd{Item: tradeAdenaRow(int32(tradePrice) - 1)}, botclient.TradePressOtherOk{})
		}},
		{"an item from the buyer", func(s *spec) {
			s.opensTrade(tradeRows...)
			s.offers()
			s.feed(botclient.TradeOtherAdd{Item: tradeAdenaRow(int32(tradePrice))}, botclient.TradeOtherAdd{Item: tradeBlade})
		}},
		{"in a fight with the buyer paid", func(s *spec) {
			s.opensTrade(tradeRows...)
			s.offers()
			s.feed(botclient.TradeOtherAdd{Item: tradeAdenaRow(int32(tradePrice))}, botclient.AutoAttackStart{ObjectID: selfID})
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := tradeSeller(t, tradeConfig(), 100, tradePots, tradeStack)
			s.accepts()
			tt.play(s)
			s.wantsCancel(10 * time.Second)
		})
	}
}

// Features: trade.
//
// A trade open longer than the persona's Timeout is cancelled, not before.
func TestSpecTradeTimeout(t *testing.T) {
	cfg := tradeConfig()
	cfg.Persona.Trade.Timeout = 30 * time.Second
	s := tradeSeller(t, cfg, 100, tradeStack)
	s.accepts()
	s.opensTrade(tradeRows...)
	opened := s.now
	s.offers()
	s.feed(botclient.TradeOtherAdd{Item: tradeAdenaRow(int32(tradePrice) - 1)})
	s.tradeQuiet(opened.Add(29 * time.Second).Sub(s.now))
	s.wantsCancel(5 * time.Second)
}

// Features: trade, rest.
//
// A cancel the server never answers holds the bot in its trade for 10 s,
// then the bot forgets the trade: the rest it wanted comes only after.
func TestSpecTradeCancelForgotten(t *testing.T) {
	s := tradeSeller(t, tradeConfig(), 100, tradeStack)
	s.accepts()
	s.opensTrade(tradeRows...)
	s.feed(botclient.TradePressOtherOk{}) // locked before the bot's add: cancelled
	s.wantsCancel(10 * time.Second)
	cancelled := s.now
	s.feed(vitals(10, 100))
	s.tradeQuiet(cancelled.Add(9 * time.Second).Sub(s.now))
	rule, p := s.next(5 * time.Second)
	if rule != "rest" || p != botwire.ClientPacket(sitToggle) {
		t.Fatalf("next frame = rule %q %#v, want rest sitting down once the trade is forgotten", rule, p)
	}
}

// Features: trade, rest.
//
// An open trade holds the bot (the rest it wants waits), and the server's
// SendTradeDone, settled or not, ends the hold.
func TestSpecTradeCancelledByServer(t *testing.T) {
	s := tradeSeller(t, tradeConfig(), 100, tradeStack)
	s.accepts()
	s.opensTrade(tradeRows...)
	s.offers()
	s.feed(vitals(10, 100))
	s.tradeQuiet(20 * time.Second) // the open trade holds the bot
	s.feed(botclient.SendTradeDone{Success: false})
	rule, p := s.next(10 * time.Second)
	if rule != "rest" || p != botwire.ClientPacket(sitToggle) {
		t.Fatalf("next frame = rule %q %#v, want rest once the trade is over", rule, p)
	}
}

// Features: trade.
//
// An exempt partner (a GM) takes whatever the bot has no price for: the bot
// offers nothing and confirms only after the partner did, with the partner in
// range.
func TestSpecTradeExemptConfirmsAfterPartner(t *testing.T) {
	s := tradeSeller(t, tradeExemptConfig(), 100)
	s.accepts()
	s.opensTrade()
	s.tradeQuiet(20 * time.Second) // it offers nothing and does not press first
	s.feed(botclient.TradeOtherAdd{Item: tradeAdenaRow(500)})
	s.tradeQuiet(20 * time.Second)
	s.feed(botclient.TradePressOtherOk{})
	s.want(10*time.Second, tradeRule, botwire.ClientTradeDone{Confirm: true})
}

// Features: trade.
//
// An exempt partner's confirm waits for the partner to stand in range, as
// any confirm does.
func TestSpecTradeExemptRange(t *testing.T) {
	s := tradeSeller(t, tradeExemptConfig(), 300)
	s.accepts()
	s.opensTrade()
	s.feed(botclient.TradePressOtherOk{})
	s.tradeQuiet(20 * time.Second)
	s.feed(botclient.TeleportToLocation{ObjectID: tradeBuyer, Pos: botclient.Point{Y: 100}})
	s.want(10*time.Second, tradeRule, botwire.ClientTradeDone{Confirm: true})
}

// Features: trade.
//
// An exempt partner's gift is taken while the bot's load is at most MaxLoad
// percent of its limit, and with the item weights known while the load with
// the gift is: over it, or a gift of a template the weights do not list, the
// bot cancels (the server settles a trade only if both fit,
// ReceiverWeightFits).
func TestSpecTradeExemptLoad(t *testing.T) {
	weights := botclient.SetWeights
	for _, tt := range []struct {
		name    string
		load    int32
		weights map[int32]int32
		gift    botclient.TradeItem
		take    bool
	}{
		{"within the load", 50, nil, tradeBlade, true},
		{"over the load", 51, nil, tradeBlade, false},
		{"within the load with the gift's weight", 40, map[int32]int32{1: 10}, tradeBlade, true},
		{"over the load with the gift's weight", 40, map[int32]int32{1: 11}, tradeBlade, false},
		{"a gift of weight per unit", 40, map[int32]int32{1: 4}, botclient.TradeItem{ObjectID: tradeGift, TemplateID: 1, Count: 2}, true},
		{"a gift of weight per unit over", 40, map[int32]int32{1: 4}, botclient.TradeItem{ObjectID: tradeGift, TemplateID: 1, Count: 3}, false},
		{"a gift the weights do not list", 10, map[int32]int32{2: 1}, tradeBlade, false},
		{"adena only", 90, nil, tradeAdenaRow(1000), true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := tradeExemptConfig()
			if tt.weights != nil {
				cfg.Travel = &botclient.TravelMap{}
				weights(cfg.Travel, tt.weights)
			}
			self := me(0, 20, 0)
			self.Load, self.MaxLoad = tt.load, 100
			s := newSpec(t, cfg)
			s.enter(self, tradeSeen(100))
			s.accepts()
			s.opensTrade()
			s.feed(botclient.TradeOtherAdd{Item: tt.gift}, botclient.TradePressOtherOk{})
			if tt.take {
				s.want(10*time.Second, tradeRule, botwire.ClientTradeDone{Confirm: true})
			} else {
				s.wantsCancel(10 * time.Second)
			}
		})
	}
}

// Features: trade, store.
//
// A bot with no price of its own sells the loot its store would sell, at the
// store's price: the markup on half the reference price. A stack its keep
// hook keeps is not for sale at any price, the policy's own included.
func TestSpecTradeStorePrice(t *testing.T) {
	const reference, markup = 400, 150
	unit := int64(reference/2) * markup / 100
	for _, tt := range []struct {
		name  string
		edit  func(*botclient.BrainConfig)
		price int64 // the adena that pays, 0 for a declined request
	}{
		{"loot at the store's price", func(*botclient.BrainConfig) {}, unit * int64(tradeCount)},
		{"loot the hook keeps", func(c *botclient.BrainConfig) {
			c.Persona.Holds = func(*botclient.World, botclient.Item) botclient.Hold { return botclient.Hold{Keep: true} }
		}, 0},
		{"loot the hook keeps, priced by the policy", func(c *botclient.BrainConfig) {
			c.Persona.Trade.Prices = map[int32]int32{tradeTmpl: tradeUnit}
			c.Persona.Holds = func(*botclient.World, botclient.Item) botclient.Hold { return botclient.Hold{Keep: true} }
		}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Persona.Store.MinMarkup, cfg.Persona.Store.MaxMarkup = markup, markup
			cfg.Travel = &botclient.TravelMap{}
			botclient.SetMarketPrices(cfg.Travel, map[int32]int32{tradeTmpl: reference})
			tt.edit(&cfg)
			s := tradeSeller(t, cfg, 100, tradeStack)
			if tt.price == 0 {
				s.declines()
				return
			}
			s.accepts()
			s.opensTrade(tradeRows...)
			s.offers()
			s.feed(botclient.TradeOtherAdd{Item: tradeAdenaRow(int32(tt.price) - 1)})
			s.tradeQuiet(10 * time.Second)
			s.feed(botclient.TradeOtherAdd{Item: tradeAdenaRow(1)})
			s.want(10*time.Second, tradeRule, botwire.ClientTradeDone{Confirm: true})
		})
	}
}
