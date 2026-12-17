package botclient_test

// The market's specs (docs/new-brain.md section 2, package market): the visit
// to another player's private store, seen from outside. The store frames
// (RequestPrivateStoreBuy, RequestPrivateStoreSell) have no decoder in the
// suite, so a spec reads them raw through marketFrame and compares their
// bytes with the encoder's: the encoders round-trip against the shared
// module's decoders (botwire client_fields_test.go).

import (
	"bytes"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The market's cast: the seller whose sell store the bot buys at, the Greater
// and Lesser Healing Potions it is short of, and their reference prices.
const (
	marketSeller     int32 = 0x10000050
	marketGreater    int32 = 1539
	marketGreaterRef int32 = 300
	marketLesserRef  int32 = 100
	// marketInteractRange is the server's interaction distance: the first
	// click on a store's owner comes from within it, and the server walks the
	// bot the rest (network/targeting.go thinkInteract).
	marketInteractRange = 150
)

// marketConfig is a level 15 mystic whose only supply is a trip target of 10
// Greater Healing Potions and 50 Lesser ones (SupplyPolicy.Extra), with the
// grocer's list selling the Lesser at 103 from a spawn far off, and the two
// reference prices set. Nothing else it wants is bought.
func marketConfig(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	p := &cfg.Persona
	p.AutoShots, p.Potions, p.Supply.Escapes, p.Gear.Buy = false, nil, 0, false
	p.Shop.Restock = nil
	p.Supply.Extra = func(*botclient.World) map[int32]int32 {
		return map[int32]int32{marketGreater: 10, botclient.LesserPotion: 50}
	}
	cfg.Nav = botclient.FixtureNav(t)
	cfg.Travel = botclient.FixtureTravelMap()
	botclient.AddShops(cfg.Travel, map[int32][]botclient.Point{grocerNPC: {grocerSpawn}}, grocerBuyList)
	botclient.SetMarketPrices(cfg.Travel, map[int32]int32{marketGreater: marketGreaterRef, botclient.LesserPotion: marketLesserRef})
	return cfg
}

// marketBot enters a marketConfig bot at the origin carrying 10000 adena and
// the 50 Lesser Healing Potions of its target, short of the Greater ones.
func marketBot(t *testing.T, cfg botclient.BrainConfig, sight ...botclient.Event) *spec {
	t.Helper()
	return marketBotWith(t, cfg, me(botclient.ClassHumanMystic, 15, 0), marketItems(adena(10000), potions(50)), sight...)
}

// marketItems is the bot's item list: items and no weapon, which would be a
// gear want of its own.
func marketItems(items ...botclient.Item) botclient.ItemList { return botclient.ItemList{Items: items} }

// marketBotWith is marketBot as self, carrying items.
func marketBotWith(t *testing.T, cfg botclient.BrainConfig, self botclient.UserInfo, items botclient.ItemList, sight ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(append([]botclient.Event{self, items}, sight...)...)
	return s
}

// marketMetered is cfg counting its errands' give-ups in the registry returned.
func marketMetered(cfg botclient.BrainConfig) (botclient.BrainConfig, *botmetrics.Registry) {
	reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: botclient.GiveUpNames()})
	cfg.Metrics = reg.NewBot()
	return cfg, reg
}

// marketGiveUps are the give-ups of the market errand so far, by step and
// reason.
func marketGiveUps(reg *botmetrics.Registry, now time.Time) map[string]uint64 {
	out := map[string]uint64{}
	for k, n := range reg.Collect(now).ErrandGiveUps {
		if strings.HasPrefix(k, "market/") && n > 0 {
			out[k] = n
		}
	}
	return out
}

// marketWantGiveUps fails the spec unless the market's give-ups are want.
func (s *spec) marketWantGiveUps(reg *botmetrics.Registry, want map[string]uint64) {
	s.t.Helper()
	if got := marketGiveUps(reg, s.now); !maps.Equal(got, want) {
		s.t.Fatalf("give-ups of the market = %v, want %v", got, want)
	}
}

// marketStore is the sell store of player id at x on the x axis.
func marketStore(id, x int32) botclient.CharInfo {
	return botclient.CharInfo{ObjectID: id, Name: "seller", Pos: botclient.Point{X: x}, StoreType: 1}
}

// marketFrame plays s on to the next frame the market wrote and returns it raw.
// What the bot writes between, under no rule (its position reports) or under
// another, is passed over.
func (s *spec) marketFrame(within time.Duration) botclient.Sent {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		for len(s.sent) > 0 {
			f := s.sent[0]
			s.sent = s.sent[1:]
			if f.Rule == "market" {
				return f
			}
		}
		due := s.d.Due()
		if due.IsZero() || due.After(deadline) {
			s.t.Fatalf("no frame within %s", within)
		}
		s.now = due
		if _, err := s.d.Wake(due); err != nil {
			s.t.Fatalf("wake: %v", err)
		}
		s.sent = append(s.sent, s.d.Sent()...)
	}
}

// marketWantRaw fails the spec unless the next frame written, within the
// bound, is the market's and is exactly want.
func (s *spec) marketWantRaw(within time.Duration, want []byte) {
	s.t.Helper()
	f := s.marketFrame(within)
	if !bytes.Equal(f.Frame, want) {
		s.t.Fatalf("next frame of the market = %x, want %x", f.Frame, want)
	}
}

// marketClick fails the spec unless the market's next frame is a click on owner.
func (s *spec) marketClick(within time.Duration, owner int32) {
	s.t.Helper()
	f := s.marketFrame(within)
	p, err := botwire.DecodeClientPacket(f.Frame)
	if a, ok := p.(botwire.ClientAction); err != nil || !ok || a.ObjectID != owner {
		s.t.Fatalf("next frame of the market = %x (%#v, %v), want a click on %#x", f.Frame, p, err, owner)
	}
}

// marketClicks fails the spec unless the market's next two frames are its two
// clicks on owner, the second once the server shows the selection.
func (s *spec) marketClicks(owner int32) {
	s.t.Helper()
	s.marketClick(10*time.Second, owner)
	s.feed(botclient.MyTargetSelected{ObjectID: owner})
	s.marketClick(10*time.Second, owner)
}

// marketSilent plays s on for d and fails the spec if the market wrote a frame.
func (s *spec) marketSilent(d time.Duration) {
	s.t.Helper()
	if n := s.rulesFor(d)["market"]; n != 0 {
		s.t.Fatalf("the market wrote %d frames within %s, want none", n, d)
	}
}

// marketList is the owner's sell store window: the rows of items, the bot's
// adena as the buyer's.
func marketList(owner int32, items ...botclient.StoreItem) botclient.PrivateStoreListSell {
	return botclient.PrivateStoreListSell{OwnerID: owner, BuyerAdena: 10000, Items: items}
}

// Features: market.
//
// A bot short of Greater Healing Potions, with a sell store in reach, clicks
// its owner twice, buys what the list shows under the price cap with one
// request, cheapest first, each row at its listed price, and leaves the owner
// alone for a while after the purchase.
func TestSpecMarketVisitBuys(t *testing.T) {
	s := marketBot(t, marketConfig(t), marketStore(marketSeller, 80))
	s.marketClicks(marketSeller)
	s.feed(marketList(marketSeller,
		botclient.StoreItem{ObjectID: 901, TemplateID: marketGreater, Count: 20, Price: 450, ReferencePrice: marketGreaterRef},
		botclient.StoreItem{ObjectID: 902, TemplateID: marketGreater, Count: 5, Price: 460, ReferencePrice: marketGreaterRef},
		botclient.StoreItem{ObjectID: 900, TemplateID: marketGreater, Count: 4, Price: 400, ReferencePrice: marketGreaterRef},
	))
	// The 4 at 400, then 6 of the 20 at 450; the row at 460 is over 1.5 times
	// the reference price.
	s.marketWantRaw(5*time.Second, botwire.EncodeRequestPrivateStoreBuy(marketSeller, []botwire.StoreRow{
		{Object: 900, Count: 4, Price: 400}, {Object: 901, Count: 6, Price: 450},
	}))
	// The list again is no window the visit opened: no second request.
	s.feed(marketList(marketSeller, botclient.StoreItem{ObjectID: 900, TemplateID: marketGreater, Count: 4, Price: 400, ReferencePrice: marketGreaterRef}))
	s.marketSilent(time.Second)
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemModified, Item: adena(10000 - 4*400 - 6*450)},
		{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 950, TemplateID: marketGreater, Count: 10, SubCategory: 5}},
	}})
	s.marketSilent(time.Minute)
}

// Features: market.
//
// A store whose list never comes is given up on after the reply timeout, not
// before, as unanswered; its owner is left alone for the cooldown, and
// clicked again once it is over.
func TestSpecMarketNoList(t *testing.T) {
	cfg, reg := marketMetered(marketConfig(t))
	s := marketBot(t, cfg, marketStore(marketSeller, 80))
	s.marketClicks(marketSeller)
	s.holds("market", botclient.MarketReplyTimeout-time.Second)
	s.marketWantGiveUps(reg, nil)
	// The give-up comes with the first decision past the timeout, within the
	// 15 seconds; the cooldown runs from it.
	s.marketSilent(15 * time.Second)
	s.marketWantGiveUps(reg, map[string]uint64{"market/list/unanswered": 1})
	s.marketSilent(cfg.Persona.Market.Cooldown - 20*time.Second)
	s.marketClick(time.Minute, marketSeller)
}

// Features: market.
//
// A purchase the server refused in silence (a price off the list, the bot
// short of weight or adena) is waited on for the reply timeout, then given up
// as unanswered, with no second request, and its owner is left alone.
func TestSpecMarketNoPurchaseAnswer(t *testing.T) {
	cfg, reg := marketMetered(marketConfig(t))
	s := marketBot(t, cfg, marketStore(marketSeller, 80))
	s.marketClicks(marketSeller)
	list := marketList(marketSeller, botclient.StoreItem{ObjectID: 900, TemplateID: marketGreater, Count: 4, Price: 400, ReferencePrice: marketGreaterRef})
	s.feed(list)
	s.marketWantRaw(5*time.Second, botwire.EncodeRequestPrivateStoreBuy(marketSeller, []botwire.StoreRow{{Object: 900, Count: 4, Price: 400}}))
	s.holds("market", botclient.MarketReplyTimeout-time.Second)
	s.marketWantGiveUps(reg, nil)
	s.marketSilent(15 * time.Second)
	s.marketWantGiveUps(reg, map[string]uint64{"market/request/unanswered": 1})
	s.feed(list)
	s.marketSilent(time.Minute)
}

// Features: market.
//
// A store the bot goes to is lost when its owner closes it or leaves sight
// before the list comes: the visit ends as lost. One that closes after the
// request went out sold out to it, and is no give-up.
func TestSpecMarketStoreLost(t *testing.T) {
	closed := marketStore(marketSeller, 80)
	closed.StoreType = 0
	tests := []struct {
		name     string
		afterAsk bool
		event    botclient.Event
		gaveUp   map[string]uint64
	}{
		{name: "closed before the list", event: closed, gaveUp: map[string]uint64{"market/list/lost": 1}},
		{name: "out of sight before the list", event: botclient.DeleteObject{ObjectID: marketSeller}, gaveUp: map[string]uint64{"market/list/lost": 1}},
		{name: "closed after the request", afterAsk: true, event: closed},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, reg := marketMetered(marketConfig(t))
			s := marketBot(t, cfg, marketStore(marketSeller, 80))
			s.marketClicks(marketSeller)
			if tc.afterAsk {
				s.feed(marketList(marketSeller, botclient.StoreItem{ObjectID: 900, TemplateID: marketGreater, Count: 4, Price: 400, ReferencePrice: marketGreaterRef}))
				s.marketFrame(5 * time.Second)
			}
			s.feed(tc.event)
			s.marketSilent(time.Minute)
			s.marketWantGiveUps(reg, tc.gaveUp)
		})
	}
}

// Features: market.
//
// The first click on a store comes from within the server's interaction
// distance: the bot walks up to it first, its legs under the market, and the
// server walks it the rest.
func TestSpecMarketWalksUp(t *testing.T) {
	const x = 600
	s := marketBot(t, marketConfig(t), marketStore(marketSeller, x))
	for range 50 {
		f := s.marketFrame(10 * time.Second)
		p, err := botwire.DecodeClientPacket(f.Frame)
		if err != nil || f.Rule != "market" {
			t.Fatalf("frame %x of rule %q: %v, want a walk or a click of the market", f.Frame, f.Rule, err)
		}
		switch p := p.(type) {
		case botwire.ClientMoveBackwardToLocation:
			s.feed(placed(botclient.Point(p.To)))
		case botwire.ClientAction:
			if p.ObjectID != marketSeller {
				t.Fatalf("click on %#x, want the seller", p.ObjectID)
			}
			if away := x - p.Origin.X; away < 0 || away > marketInteractRange {
				t.Fatalf("clicked from %d away, want within %d", away, marketInteractRange)
			}
			return
		default:
			t.Fatalf("frame %#v of the market, want a walk or a click", p)
		}
	}
	t.Fatal("the bot never clicked the seller")
}

// Features: market.
//
// A server that never shows the selection is clicked at VisitClicks times,
// then given up on as clicks; the owner is left alone.
func TestSpecMarketClickLimit(t *testing.T) {
	cfg, reg := marketMetered(marketConfig(t))
	s := marketBot(t, cfg, marketStore(marketSeller, 80))
	if got := s.rulesFor(time.Minute)["market"]; got != botclient.VisitClicks {
		t.Fatalf("the market wrote %d frames, want %d clicks", got, botclient.VisitClicks)
	}
	s.marketWantGiveUps(reg, map[string]uint64{"market/talk/clicks": 1})
}

// marketVisits plays s on for d and reports whether the market wrote a frame.
func (s *spec) marketVisits(d time.Duration) bool {
	s.t.Helper()
	return s.rulesFor(d)["market"] > 0
}

// Features: market.
//
// A visit starts only for a bot that wants something a store may sell, with
// adena past its reserve, a travel map to price the rows by, a price cap
// over zero and no karma.
func TestSpecMarketVisitStarts(t *testing.T) {
	greater := stack(103, marketGreater, 10)
	tests := []struct {
		name  string
		edit  func(cfg *botclient.BrainConfig, self *botclient.UserInfo, items *[]botclient.Item)
		visit bool
	}{
		{name: "short of a supply, adena to spend", visit: true},
		{name: "nothing wanted", edit: func(_ *botclient.BrainConfig, _ *botclient.UserInfo, items *[]botclient.Item) {
			*items = append(*items, greater)
		}},
		{name: "adena within the reserve", edit: func(cfg *botclient.BrainConfig, _ *botclient.UserInfo, items *[]botclient.Item) {
			*items = []botclient.Item{adena(cfg.Persona.Shop.KeepAdena), potions(50)}
		}},
		{name: "no travel map", edit: func(cfg *botclient.BrainConfig, _ *botclient.UserInfo, _ *[]botclient.Item) { cfg.Travel = nil }},
		{name: "a price cap of nothing", edit: func(cfg *botclient.BrainConfig, _ *botclient.UserInfo, _ *[]botclient.Item) {
			cfg.Persona.Market.MaxOverReference = 0
		}},
		{name: "karma", edit: func(_ *botclient.BrainConfig, self *botclient.UserInfo, _ *[]botclient.Item) { self.Karma = 20 }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, self, items := marketConfig(t), me(botclient.ClassHumanMystic, 15, 0), []botclient.Item{adena(10000), potions(50)}
			if tc.edit != nil {
				tc.edit(&cfg, &self, &items)
			}
			s := marketBotWith(t, cfg, self, marketItems(items...), marketStore(marketSeller, 80))
			if got := s.marketVisits(30 * time.Second); got != tc.visit {
				t.Fatalf("the market wrote a frame = %t, want %t", got, tc.visit)
			}
		})
	}
}

// Features: market.
//
// Of the players in sight, only a sell store whose owner is alive and neither
// flagged, with karma nor attackable without force is clicked: a package
// store sells only its whole list, a buy store or a workshop opens another
// window, and the server attacks the others on the second click instead of
// opening their store.
func TestSpecMarketStoreChoice(t *testing.T) {
	store := func(edit func(*botclient.CharInfo)) botclient.CharInfo {
		c := marketStore(marketSeller, 80)
		edit(&c)
		return c
	}
	tests := []struct {
		name  string
		sight []botclient.Event
		visit bool
	}{
		{name: "a sell store", sight: []botclient.Event{marketStore(marketSeller, 80)}, visit: true},
		{name: "a package store", sight: []botclient.Event{store(func(c *botclient.CharInfo) { c.StoreType = 8 })}},
		{name: "a buy store", sight: []botclient.Event{store(func(c *botclient.CharInfo) { c.StoreType = 3 })}},
		{name: "a workshop", sight: []botclient.Event{store(func(c *botclient.CharInfo) { c.StoreType = 5 })}},
		{name: "a flagged owner", sight: []botclient.Event{store(func(c *botclient.CharInfo) { c.PvPFlag = 1 })}},
		{name: "an owner with karma", sight: []botclient.Event{store(func(c *botclient.CharInfo) { c.Karma = 50 })}},
		{name: "an owner attackable without force", sight: []botclient.Event{
			marketStore(marketSeller, 80), botclient.RelationChanged{ObjectID: marketSeller, AutoAttackable: true},
		}},
		{name: "a dead owner", sight: []botclient.Event{marketStore(marketSeller, 80), botclient.Die{ObjectID: marketSeller}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := marketBot(t, marketConfig(t), tc.sight...)
			if got := s.marketVisits(30 * time.Second); got != tc.visit {
				t.Fatalf("the market wrote a frame = %t, want %t", got, tc.visit)
			}
		})
	}
}

// Features: market.
//
// Of two sell stores in sight the nearer is visited first.
func TestSpecMarketNearestStore(t *testing.T) {
	const near, far int32 = 0x10000051, 0x10000052
	s := marketBot(t, marketConfig(t), marketStore(far, 120), marketStore(near, 60))
	s.marketClick(10*time.Second, near)
}

// Features: market.
//
// A sitting bot stands up before it clicks a store's owner.
func TestSpecMarketStandsUp(t *testing.T) {
	s := marketBot(t, marketConfig(t))
	s.feed(botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting})
	s.feed(marketStore(marketSeller, 80))
	f := s.marketFrame(10 * time.Second)
	if p, err := botwire.DecodeClientPacket(f.Frame); err != nil || p != botwire.ClientPacket(sitToggle) {
		t.Fatalf("first frame of the market = %x (%#v, %v), want the stand up", f.Frame, p, err)
	}
	s.feed(botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitStanding})
	s.marketClick(10*time.Second, marketSeller)
}

// Features: market.
//
// What a list buys: each row at its listed price and no more than the cap
// over the reference price the row carries, else the travel map's, and no
// more than a spawned merchant's price for the item; cheapest first, no more
// than the want and the adena past the reserve allow.
func TestSpecMarketRows(t *testing.T) {
	row := func(obj, item, count, price, ref int32) botclient.StoreItem {
		return botclient.StoreItem{ObjectID: obj, TemplateID: item, Count: count, Price: price, ReferencePrice: ref}
	}
	buys := func(rows ...botwire.StoreRow) []botwire.StoreRow { return rows }
	const soulshot int32 = 1835
	tests := []struct {
		name   string
		adena  int32 // the list's buyer adena, 10000 for 0
		rows   []botclient.StoreItem
		want   []botwire.StoreRow
		reason string
	}{
		{name: "at 150 % of the reference", rows: []botclient.StoreItem{row(901, marketGreater, 5, 450, 300)}, want: buys(botwire.StoreRow{Object: 901, Count: 5, Price: 450})},
		{name: "over 150 % of the reference", rows: []botclient.StoreItem{row(901, marketGreater, 5, 451, 300)}},
		{name: "the map's price for a row with none", rows: []botclient.StoreItem{row(901, marketGreater, 5, 450, 0)}, want: buys(botwire.StoreRow{Object: 901, Count: 5, Price: 450})},
		{name: "over the map's price for a row with none", rows: []botclient.StoreItem{row(901, marketGreater, 5, 451, 0)}},
		{name: "at the merchant's price", rows: []botclient.StoreItem{row(901, botclient.LesserPotion, 5, 103, 100)}, want: buys(botwire.StoreRow{Object: 901, Count: 5, Price: 103})},
		{name: "over the merchant's price, under the cap", rows: []botclient.StoreItem{row(901, botclient.LesserPotion, 5, 104, 100)}},
		{name: "cheapest first", rows: []botclient.StoreItem{row(901, marketGreater, 3, 400, 300), row(902, marketGreater, 3, 350, 300)}, want: buys(botwire.StoreRow{Object: 902, Count: 3, Price: 350}, botwire.StoreRow{Object: 901, Count: 3, Price: 400})},
		{name: "no more than the want", rows: []botclient.StoreItem{row(901, marketGreater, 20, 300, 300)}, want: buys(botwire.StoreRow{Object: 901, Count: 10, Price: 300})},
		{name: "an item not wanted", rows: []botclient.StoreItem{row(901, soulshot, 500, 1, 1)}},
		{name: "no more than the adena past the reserve pays", adena: 1400, rows: []botclient.StoreItem{row(901, marketGreater, 5, 400, 300)}, want: buys(botwire.StoreRow{Object: 901, Count: 1, Price: 400})},
		{name: "adena at the reserve", adena: 1000, rows: []botclient.StoreItem{row(901, marketGreater, 5, 400, 300)}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, reg := marketMetered(marketConfig(t))
			s := marketBotWith(t, cfg, me(botclient.ClassHumanMystic, 15, 0), marketItems(adena(10000), potions(10)), marketStore(marketSeller, 80))
			s.marketClicks(marketSeller)
			list := marketList(marketSeller, tc.rows...)
			if tc.adena != 0 {
				list.BuyerAdena = tc.adena
			}
			s.feed(list)
			if tc.want == nil {
				// Nothing to buy ends the visit, with no give-up, and the
				// owner is left alone though the bot still wants.
				s.marketSilent(time.Minute)
				s.marketWantGiveUps(reg, nil)
				return
			}
			s.marketWantRaw(5*time.Second, botwire.EncodeRequestPrivateStoreBuy(marketSeller, tc.want))
		})
	}
}

// Features: market.
//
// A package store sells only its whole list: a list marked packaged buys
// nothing, and ends the visit.
func TestSpecMarketPackagedList(t *testing.T) {
	cfg, reg := marketMetered(marketConfig(t))
	s := marketBot(t, cfg, marketStore(marketSeller, 80))
	s.marketClicks(marketSeller)
	list := marketList(marketSeller, botclient.StoreItem{ObjectID: 901, TemplateID: marketGreater, Count: 5, Price: 300, ReferencePrice: marketGreaterRef})
	list.Packaged = true
	s.feed(list)
	s.marketSilent(time.Minute)
	s.marketWantGiveUps(reg, nil)
}

// The buyer of the sale specs: a buy store of player marketBuyer, listing
// what it wants.
const marketBuyer int32 = 0x10000060

// marketSaleConfig is a marketConfig bot with nothing to buy and junk to sell
// from one stack (SellAt 1), the animal skin's reference price 10 and the
// merchant's buy-back half of it.
func marketSaleConfig(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := marketConfig(t)
	cfg.Persona.Supply.Extra = nil
	cfg.Persona.Shop.SellAt = 1
	botclient.SetMarketPrices(cfg.Travel, map[int32]int32{animalSkin: 10})
	return cfg
}

// marketBuyStore is the buy store of player id at x on the x axis.
func marketBuyStore(id, x int32) botclient.CharInfo {
	c := marketStore(id, x)
	c.Name, c.StoreType = "buyer", 3
	return c
}

// marketSkinList is owner's buy store window wanting wanted animal skins at
// price, filled with the bot's skins (object 102), and thread it holds none of.
func marketSkinList(owner, price, wanted int32) botclient.PrivateStoreListBuy {
	return botclient.PrivateStoreListBuy{OwnerID: owner, Items: []botclient.BuyStoreItem{
		{TemplateID: 1831, Count: 0, ReferencePrice: 1, Price: 5, Wanted: 50},
		{ObjectID: skins.ObjectID, TemplateID: animalSkin, Count: skins.Count, ReferencePrice: 10, Price: price, Wanted: wanted},
	}}
}

// Features: market.
//
// A bot with junk to sell reads the list of a buy store in sight, and sells
// it the stack at the row's price and object id with one request, when the
// store pays over the merchant's buy-back (half the reference price), as many
// as the store still wants; a stack the keep hook keeps is never sold.
func TestSpecMarketSale(t *testing.T) {
	sold := func(count, price int32) []byte {
		return botwire.EncodeRequestPrivateStoreSell(marketBuyer, []botwire.SaleRow{{Object: skins.ObjectID, TemplateID: animalSkin, Count: count, Price: price}})
	}
	tests := []struct {
		name   string
		list   botclient.PrivateStoreListBuy
		keep   bool
		wanted []byte
	}{
		{name: "70 % of the reference", list: marketSkinList(marketBuyer, 7, 20), wanted: sold(10, 7)},
		{name: "60 % of the reference", list: marketSkinList(marketBuyer, 6, 20), wanted: sold(10, 6)},
		{name: "the merchant's buy-back", list: marketSkinList(marketBuyer, 5, 20)},
		{name: "a store wanting fewer than the stack", list: marketSkinList(marketBuyer, 7, 4), wanted: sold(4, 7)},
		{name: "a stack kept", list: marketSkinList(marketBuyer, 7, 20), keep: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, reg := marketMetered(marketSaleConfig(t))
			if tc.keep {
				cfg.Persona.Holds = func(_ *botclient.World, it botclient.Item) botclient.Hold {
					return botclient.Hold{Keep: it.TemplateID == animalSkin}
				}
			}
			s := marketBotWith(t, cfg, me(botclient.ClassHumanMystic, 15, 0), marketItems(adena(10000), skins), marketBuyStore(marketBuyer, 80))
			if tc.keep {
				// Nothing to sell: the store is not visited at all.
				if s.marketVisits(time.Minute) {
					t.Fatal("the market visited a buy store with nothing to sell")
				}
				return
			}
			s.marketClicks(marketBuyer)
			s.feed(tc.list)
			if tc.wanted == nil {
				s.marketSilent(time.Minute)
				s.marketWantGiveUps(reg, nil)
				return
			}
			s.marketWantRaw(5*time.Second, tc.wanted)
			// The list again is no window the visit opened: no second request.
			s.feed(tc.list)
			s.marketSilent(time.Second)
			s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
				{State: botclient.ItemRemoved, Item: skins}, {State: botclient.ItemAdded, Item: adena(70)},
			}})
			s.marketSilent(time.Minute)
			s.marketWantGiveUps(reg, nil)
		})
	}
}

// Features: market.
//
// A sale the server refused in silence (the owner short of adena, weight or
// slots) is given up on as unanswered after the reply timeout, with no second
// request.
func TestSpecMarketSaleUnanswered(t *testing.T) {
	cfg, reg := marketMetered(marketSaleConfig(t))
	s := marketBotWith(t, cfg, me(botclient.ClassHumanMystic, 15, 0), marketItems(adena(10000), skins), marketBuyStore(marketBuyer, 80))
	s.marketClicks(marketBuyer)
	list := marketSkinList(marketBuyer, 7, 20)
	s.feed(list)
	s.marketFrame(5 * time.Second)
	s.holds("market", botclient.MarketReplyTimeout-time.Second)
	s.marketWantGiveUps(reg, nil)
	s.marketSilent(15 * time.Second)
	s.marketWantGiveUps(reg, map[string]uint64{"market/request/unanswered": 1})
	s.feed(list)
	s.marketSilent(time.Minute)
}

// Features: market.
//
// A buy store no listing names is read to see if it pays for the junk, but
// only once per peek gap: a second store in sight is left alone until the
// gap since the first read has passed.
func TestSpecMarketPeekGap(t *testing.T) {
	const second int32 = 0x10000061
	cfg := marketSaleConfig(t)
	gap := cfg.Persona.Market.PeekGap
	s := marketBotWith(t, cfg, me(botclient.ClassHumanMystic, 15, 0), marketItems(adena(10000), skins), marketBuyStore(marketBuyer, 80))
	s.marketClicks(marketBuyer)
	s.feed(marketSkinList(marketBuyer, 4, 20))
	s.feed(marketBuyStore(second, 60))
	s.marketSilent(gap - 40*time.Second)
	s.marketClick(time.Minute, second)
}

// Features: market.
//
// A store is left alone for the cooldown after a purchase too, though the bot
// still wants what the store did not list enough of, and visited again once it
// is over.
func TestSpecMarketCooldownAfterPurchase(t *testing.T) {
	cfg := marketConfig(t)
	s := marketBot(t, cfg, marketStore(marketSeller, 80))
	s.marketClicks(marketSeller)
	s.feed(marketList(marketSeller, botclient.StoreItem{ObjectID: 900, TemplateID: marketGreater, Count: 1, Price: 300, ReferencePrice: marketGreaterRef}))
	s.marketWantRaw(5*time.Second, botwire.EncodeRequestPrivateStoreBuy(marketSeller, []botwire.StoreRow{{Object: 900, Count: 1, Price: 300}}))
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemModified, Item: adena(9700)},
		{State: botclient.ItemAdded, Item: stack(950, marketGreater, 1)},
	}})
	// The visit ends within the 15 seconds, and the cooldown runs from it.
	s.marketSilent(15 * time.Second)
	s.marketSilent(cfg.Persona.Market.Cooldown - 20*time.Second)
	s.marketClick(time.Minute, marketSeller)
}
