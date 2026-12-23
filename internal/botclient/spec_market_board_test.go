package botclient_test

// The market's specs of the board walks (docs/crafter-market.md sections 7.1
// to 7.3): a store the market board lists in the town the bot stands in, out of
// its sight, is walked to and visited as one in sight is. The bot that owns
// the store is another bot: its listing is published on the registry the spec
// shares, which is what the board seam (BoardPublish) stands for.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

const (
	// boardPlace is where the stores of the board specs stand: in the town of
	// the registry at the origin, out of sight of the bot, and within the
	// 300 units (botclient.VisitArrive) the walk stops short of.
	boardPlace int32 = 2500
	// boardTownFar is a place in the registry's other town.
	boardTownFar int32 = 100500
	// boardThread is a template no spec's bot sells.
	boardThread int32 = 1831
)

// boardRegistry is a store registry of a town at the origin and another at
// (100000, 0), with listings published at boardPlace.
func boardRegistry(t *testing.T, listings ...botclient.MarketListing) *botclient.StoreRegistry {
	t.Helper()
	r := botclient.NewStoreRegistry([]botclient.Point{{}, {X: 100000}}, nil, 5, 150)
	for _, l := range listings {
		botclient.BoardPublish(t, r, botclient.Point{X: boardPlace}, l, specStart)
	}
	return r
}

// boardSkins is a buy store's row wanting wanted animal skins at price.
func boardSkins(price, wanted int32) botclient.BoardRow {
	return botclient.BoardRow{Item: animalSkin, Count: 20, Price: price, Wanted: wanted}
}

// marketWalk plays the market's walk legs, each ending where the server puts
// the bot, until one comes to within 300 of x on the x axis: the visit's
// listed place; the first comes within first. Any other frame of the market fails the spec.
func (s *spec) marketWalk(first time.Duration, x int32) {
	s.t.Helper()
	within := first
	for range 50 {
		f := s.marketFrame(within)
		within = 10 * time.Second
		p, err := botwire.DecodeClientPacket(f.Frame)
		mv, ok := p.(botwire.ClientMoveBackwardToLocation)
		if err != nil || !ok {
			s.t.Fatalf("next frame of the market = %x (%#v, %v), want a leg of the walk", f.Frame, p, err)
		}
		s.feed(placed(botclient.Point(mv.To)))
		if d := mv.To.X - x; d >= -300 && d <= 300 {
			return
		}
	}
	s.t.Fatalf("the walk never came within 300 of %d", x)
}

// Features: market.
//
// A bot with junk to sell, in a town whose board lists a buy store out of its
// sight that pays over the merchant's buy-back, walks to the listed place, and
// once the owner is in sight and in range clicks it twice, passing over a list
// no click of its own opened, and sells from the list its click opened with
// one request, none for the list again.
func TestSpecMarketBoardSale(t *testing.T) {
	cfg := marketSaleConfig(t)
	cfg.Persona.Shop.SellAt = 5 // the shop errand stays out of it
	cfg.Market = boardRegistry(t, botclient.BoardBuyStore(marketBuyer, boardSkins(7, 20)))
	s := marketBotWith(t, cfg, me(botclient.ClassHumanMystic, 15, 0), marketItems(adena(10000), skins))
	s.marketWalk(10*time.Second, boardPlace)
	s.feed(placed(botclient.Point{X: boardPlace - 80}), marketBuyStore(marketBuyer, boardPlace), marketSkinList(marketBuyer, 7, 20))
	s.marketClicks(marketBuyer)
	s.feed(marketSkinList(marketBuyer, 7, 20))
	s.marketWantRaw(5*time.Second, botwire.EncodeRequestPrivateStoreSell(marketBuyer, []botwire.SaleRow{{Object: skins.ObjectID, TemplateID: animalSkin, Count: 10, Price: 7}}))
	s.feed(marketSkinList(marketBuyer, 7, 20))
	s.marketSilent(time.Second)
}

// Features: market.
//
// Of the buy stores the board lists, a sale walks only to one in the town the
// bot stands in and out of its sight, not its own, that wants a template the
// bot sells and pays over the merchant's buy-back; a store in sight is visited
// where it stands.
func TestSpecMarketBoardSaleStart(t *testing.T) {
	tests := []struct {
		name    string
		listing botclient.MarketListing
		sight   []botclient.Event
		far     bool // the bot is in the registry's other town
		walk    bool
		click   bool
	}{
		{name: "over the buy-back: walked to", listing: botclient.BoardBuyStore(marketBuyer, boardSkins(7, 20)), walk: true},
		{name: "at the buy-back", listing: botclient.BoardBuyStore(marketBuyer, boardSkins(5, 20))},
		{name: "no longer wanted", listing: botclient.BoardBuyStore(marketBuyer, boardSkins(7, 0))},
		{name: "another template", listing: botclient.BoardBuyStore(marketBuyer, botclient.BoardRow{Item: boardThread, Count: 20, Price: 7, Wanted: 20})},
		{name: "the bot's own store", listing: botclient.BoardBuyStore(selfID, boardSkins(7, 20))},
		{name: "the bot in another town", listing: botclient.BoardBuyStore(marketBuyer, boardSkins(7, 20)), far: true},
		{name: "in sight: visited where it stands", listing: botclient.BoardBuyStore(marketBuyer, boardSkins(7, 20)), sight: []botclient.Event{marketBuyStore(marketBuyer, 80)}, click: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := marketSaleConfig(t)
			cfg.Persona.Shop.SellAt = 5
			cfg.Market = boardRegistry(t, tc.listing)
			s := marketBotWith(t, cfg, me(botclient.ClassHumanMystic, 15, 0), marketItems(adena(10000), skins), tc.sight...)
			if tc.far {
				s.feed(placed(botclient.Point{X: boardTownFar}))
			}
			switch {
			case tc.walk:
				s.marketWalk(10*time.Second, boardPlace)
			case tc.click:
				s.marketClick(10*time.Second, marketBuyer)
			default:
				s.marketSilent(time.Minute)
			}
		})
	}
}

// boardMail is the Salamander Mail at price, a row of a sell store's listing.
func boardMail(price int32) botclient.BoardRow {
	return botclient.BoardRow{Item: botclient.MarketMail, Count: 1, Price: price}
}

// Features: market.
//
// A bot that wants the Salamander Mail, in a town whose board lists a sell
// store out of its sight with the mail under its cap, walks to the listed
// place with no peek (the listing prices the mail), clicks the owner twice once
// in sight and range, and buys the mail at the listed price.
func TestSpecMarketBoardTrip(t *testing.T) {
	cfg := chainConfig(t)
	cfg.Market = boardRegistry(t, botclient.BoardSellStore(chainSeller, boardMail(chainMailPrice)))
	s := chainBot(t, cfg, 1000000, nil)
	s.marketWalk(10*time.Second, boardPlace)
	s.feed(placed(botclient.Point{X: boardPlace - 80}), marketStore(chainSeller, boardPlace))
	s.marketClicks(chainSeller)
	s.feed(chainMailList(chainSeller, chainMailPrice))
	s.marketWantRaw(5*time.Second, botwire.EncodeRequestPrivateStoreBuy(chainSeller, []botwire.StoreRow{{Object: chainMailObj, Count: 1, Price: chainMailPrice}}))
}

// Features: market.
//
// Of the sell stores the board lists, a visit walks only to one in the town the
// bot stands in and out of its sight, not its own, with a row a want buys
// under its cap; a store in sight is visited where it stands when its listing
// has such a row, and neither visited nor peeked at when it has none.
func TestSpecMarketBoardTripStart(t *testing.T) {
	mail := boardMail(chainMailPrice)
	tests := []struct {
		name    string
		listing botclient.MarketListing
		sight   []botclient.Event
		at      int32 // the bot is placed at x on the x axis, when not 0
		walk    bool
		click   bool
	}{
		{name: "listed in town: walked to", listing: botclient.BoardSellStore(chainSeller, mail), walk: true},
		{name: "over the cap", listing: botclient.BoardSellStore(chainSeller, boardMail(429000*3/2+1))},
		{name: "another template", listing: botclient.BoardSellStore(chainSeller, botclient.BoardRow{Item: boardThread, Count: 5, Price: 10})},
		{name: "the bot's own store", listing: botclient.BoardSellStore(selfID, mail)},
		{name: "the bot out of town", listing: botclient.BoardSellStore(chainSeller, mail), at: 50000},
		{name: "the bot in another town", listing: botclient.BoardSellStore(chainSeller, mail), at: boardTownFar},
		{name: "in sight, listing wanted: visited where it stands", listing: botclient.BoardSellStore(chainSeller, mail), sight: []botclient.Event{marketStore(chainSeller, 80)}, click: true},
		{name: "in sight, listing unwanted: neither visited nor peeked", listing: botclient.BoardSellStore(chainSeller, botclient.BoardRow{Item: boardThread, Count: 5, Price: 10}), sight: []botclient.Event{marketStore(chainSeller, 80)}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := chainConfig(t)
			cfg.Market = boardRegistry(t, tc.listing)
			s := chainBot(t, cfg, 1000000, nil, tc.sight...)
			if tc.at != 0 {
				s.feed(placed(botclient.Point{X: tc.at}))
			}
			switch {
			case tc.walk:
				s.marketWalk(10*time.Second, boardPlace)
			case tc.click:
				s.marketClick(10*time.Second, chainSeller)
			default:
				s.marketSilent(time.Minute)
			}
		})
	}
}

// Features: market.
//
// A walk to a listed sell store ends when the listing is gone from the board
// (lost), and when the bot stands at the listed place with the owner still out
// of sight (not at the spawn); either way the owner is left alone.
func TestSpecMarketBoardTripEnds(t *testing.T) {
	tests := []struct {
		name   string
		end    func(s *spec, r *botclient.StoreRegistry)
		gaveUp string
	}{
		{name: "listing gone", gaveUp: "market/walk/lost", end: func(s *spec, r *botclient.StoreRegistry) { r.Leave(chainSeller) }},
		{name: "at the place, nobody there", gaveUp: "market/walk/not_at_spawn", end: func(s *spec, _ *botclient.StoreRegistry) {
			s.feed(placed(botclient.Point{X: boardPlace}))
			s.marketSilent(time.Minute)
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, reg := marketMetered(chainConfig(t))
			board := boardRegistry(t, botclient.BoardSellStore(chainSeller, boardMail(chainMailPrice)))
			cfg.Market = board
			s := chainBot(t, cfg, 1000000, nil)
			s.marketFrame(10 * time.Second)
			tc.end(s, board)
			s.marketSilent(time.Minute)
			s.marketWantGiveUps(reg, map[string]uint64{tc.gaveUp: 1})
		})
	}
}

// Features: market.
//
// A customer carrying the chain's materials, in a town whose board lists a
// workshop out of its sight that lists the chain's recipes, walks to the listed
// place, clicks the crafter twice once in sight and range, ignores a window no
// click of its own opened, and orders only from the window its click opened.
func TestSpecMarketBoardOrder(t *testing.T) {
	cfg := chainConfig(t)
	cfg.Market = boardRegistry(t, botclient.BoardWorkshop(chainCrafter, botclient.ChainLow, botclient.ChainMid, botclient.ChainTop))
	s := chainHistory(t, cfg, 300000)
	s.marketWalk(40*time.Second, boardPlace)
	s.feed(placed(botclient.Point{X: boardPlace - 80}), chainWorkshop(boardPlace), chainWindow(300))
	s.marketClicks(chainCrafter)
	s.feed(chainWindow(300))
	s.marketWantRaw(5*time.Second, chainOrder(botclient.ChainLow))
}

// Features: market.
//
// Of the workshops the board lists, an order walks only to one in the town the
// bot stands in and out of its sight that lists every step of the chain within
// its crafter's Create Item; one in sight is visited where it stands.
func TestSpecMarketBoardOrderStart(t *testing.T) {
	all := []int32{botclient.ChainLow, botclient.ChainMid, botclient.ChainTop}
	tests := []struct {
		name    string
		listing botclient.MarketListing
		sight   []botclient.Event
		at      int32 // the bot is placed at x on the x axis, when not 0
		walk    bool
		click   bool
	}{
		{name: "listing the recipes: walked to", listing: botclient.BoardWorkshop(chainCrafter, all...), walk: true},
		{name: "not listing every step", listing: botclient.BoardWorkshop(chainCrafter, botclient.ChainLow)},
		{name: "missing the middle step", listing: botclient.BoardWorkshop(chainCrafter, botclient.ChainLow, botclient.ChainTop)},
		{name: "Create Item below the top recipe", listing: botclient.BoardWorkshopAt(chainCrafter, 1, all...)},
		{name: "Create Item at the top recipe", listing: botclient.BoardWorkshopAt(chainCrafter, 2, all...), walk: true},
		{name: "the bot in another town", listing: botclient.BoardWorkshop(chainCrafter, all...), at: boardTownFar},
		{name: "in sight: visited where it stands", listing: botclient.BoardWorkshop(chainCrafter, all...), sight: []botclient.Event{chainWorkshop(80)}, click: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := chainConfig(t)
			cfg.Market = boardRegistry(t, tc.listing)
			s := chainHistory(t, cfg, 300000)
			s.feed(tc.sight...)
			if tc.at != 0 {
				s.feed(placed(botclient.Point{X: tc.at}))
			}
			switch {
			case tc.walk:
				s.marketWalk(40*time.Second, boardPlace)
			case tc.click:
				s.marketClick(40*time.Second, chainCrafter)
			default:
				s.marketSilent(2 * time.Minute)
			}
		})
	}
}

// Features: market.
//
// A walk to a listed buy store or workshop ends, as a sell store's does, when
// its listing is gone from the board: given up on as lost, its owner left
// alone.
func TestSpecMarketBoardEndsKinds(t *testing.T) {
	tests := []struct {
		name  string
		owner int32
	}{
		{name: "buy store", owner: marketBuyer},
		{name: "workshop", owner: chainCrafter},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var cfg botclient.BrainConfig
			var reg *botmetrics.Registry
			var s *spec
			var board *botclient.StoreRegistry
			gaveUp := map[string]uint64{"market/walk/lost": 1}
			if tc.owner == marketBuyer {
				cfg, reg = marketMetered(marketSaleConfig(t))
				cfg.Persona.Shop.SellAt = 5
				board = boardRegistry(t, botclient.BoardBuyStore(marketBuyer, boardSkins(7, 20)))
				cfg.Market = board
				s = marketBotWith(t, cfg, me(botclient.ClassHumanMystic, 15, 0), marketItems(adena(10000), skins))
			} else {
				cfg, reg = marketMetered(chainConfig(t))
				board = boardRegistry(t, botclient.BoardWorkshop(chainCrafter, botclient.ChainLow, botclient.ChainMid, botclient.ChainTop))
				cfg.Market = board
				s = chainHistory(t, cfg, 300000)
				gaveUp = chainGiveUps(gaveUp)
			}
			s.marketFrame(40 * time.Second)
			board.Leave(tc.owner)
			s.marketSilent(time.Minute)
			s.marketWantGiveUps(reg, gaveUp)
		})
	}
}
