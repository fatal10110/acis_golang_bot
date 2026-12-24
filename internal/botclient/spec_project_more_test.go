package botclient_test

// The recipe project's warehouse specs (docs/crafter-market.md 7.4, "Warehouse"
// and "Completion", package project): a bot back from a supply trip with a
// project open goes to the private warehouse's keeper and deposits its project
// stock, or withdraws a complete project's, and a project whose scroll is
// neither carried nor stored ends. The history is the customer chain's
// supply trip (withdrawBot) over the project's game data; the keeper's visit
// is the warehouse rule's frames.

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The stacks of the project the trip's bot carries, and the project's stock in
// its private warehouse.
var (
	projectCarriedScroll = botclient.Item{ObjectID: projectScrollObj, TemplateID: botclient.ProjectScroll, Count: 1}
	projectCarriedParts  = botclient.Item{ObjectID: 410, TemplateID: botclient.ProjectPart, Count: 4}
	projectStoredScroll  = botclient.WarehouseItem{ObjectID: 920, TemplateID: botclient.ProjectScroll, Count: 1}
	projectStoredParts   = botclient.WarehouseItem{ObjectID: 921, TemplateID: botclient.ProjectPart, Count: 7}
)

// projectTrip is withdrawBot over the project's data: the default project
// policy, the margin recipe's chain on the game data, and a board whose one
// workshop is the one given (projectWorkshop), or the customer chain's, which
// the project's steps are not, for nil. It returns the bot in town with the trip
// over.
func projectTrip(t *testing.T, w withdrawSetup, workshop *botclient.MarketListing) *spec {
	t.Helper()
	user := w.edit
	w.edit = func(cfg *botclient.BrainConfig) {
		cfg.Persona.Project = botclient.DefaultProjectPolicy()
		cfg.Travel = botclient.ProjectTownTravel()
		if workshop != nil {
			cfg.Market = boardRegistry(t, *workshop)
			cfg.Stores = cfg.Market
		}
		if user != nil {
			user(cfg)
		}
	}
	return withdrawBot(t, w)
}

// projectWorkshop is the board's workshop that lists recipes at Create Item
// level.
func projectWorkshop(level int32, recipes ...int32) *botclient.MarketListing {
	l := botclient.ProjectBoardWorkshop(chainCrafter, level, recipes...)
	return &l
}

// keeperPage plays the warehouse rule's visit to the keeper up to its page: the
// two clicks and the page the keeper answers.
func (s *spec) keeperPage() {
	s.t.Helper()
	s.withdrawClick()
	s.feed(botclient.MyTargetSelected{ObjectID: withdrawKeeper})
	s.withdrawClick()
	s.feed(botclient.KeeperPage(withdrawKeeper))
}

// wantPrivateLink fails the spec unless the warehouse rule's next frame is the
// keeper's private link cmd (WithdrawP, DepositP).
func (s *spec) wantPrivateLink(cmd string) {
	s.t.Helper()
	f := s.withdrawFrame(time.Minute)
	if p, err := botwire.DecodeClientPacket(f.Frame); err != nil || p != botwire.ClientPacket(valuablesBypass(cmd)) {
		s.t.Fatalf("warehouse frame %x (%#v, %v), want the private link %s", f.Frame, p, err, cmd)
	}
}

// looksThenDeposits plays the project's visit with a look first: the private
// withdrawal list, which holds stored, then the visit again for the deposit
// of rows, and returns the request frame.
func (s *spec) looksThenDeposits(stored []botclient.WarehouseItem, items []botclient.WarehouseItem) botclient.Sent {
	s.t.Helper()
	s.keeperPage()
	s.wantPrivateLink("WithdrawP")
	s.feed(botclient.WarehouseWithdrawList{Type: 1, Items: stored})
	return s.deposits(items)
}

// deposits plays the project's visit to the deposit link and the deposit list
// that holds items, and returns the request frame.
func (s *spec) deposits(items []botclient.WarehouseItem) botclient.Sent {
	s.t.Helper()
	s.keeperPage()
	s.wantPrivateLink("DepositP")
	s.feed(botclient.WarehouseDepositList{Type: 1, Items: items})
	return s.withdrawFrame(time.Minute)
}

// depositWant fails the spec unless the request frame f is the warehouse
// rule's deposit of rows.
func depositWant(t *testing.T, f botclient.Sent, rows ...botwire.WarehouseRow) {
	t.Helper()
	want := botwire.EncodeWarehouseRequest(byte(opcode.GameClientSendWarehouseDeposit), rows)
	if f.Rule != "warehouse" || !bytes.Equal(f.Frame, want) {
		t.Fatalf("request = rule %q %x, want the deposit %x", f.Rule, f.Frame, want)
	}
}

// Features: project, warehouse, supplytrip.
//
// A bot with a project open that arrives home from a supply trip goes to its
// private warehouse's keeper and deposits the project's scroll and parts, not
// the other stacks it carries: with a look first while it has not seen the
// private warehouse, as many rows as its adena pays the fee for.
func TestSpecProjectDeposits(t *testing.T) {
	carried := []botclient.Item{projectCarriedScroll, projectCarriedParts, chainCarriedX}
	deposit := []botclient.WarehouseItem{
		{ObjectID: projectScrollObj, TemplateID: botclient.ProjectScroll, Count: 1},
		{ObjectID: 410, TemplateID: botclient.ProjectPart, Count: 4},
		{ObjectID: 801, TemplateID: botclient.ChainX, Count: 2},
	}
	rowScroll, rowParts := botwire.WarehouseRow{Object: projectScrollObj, Count: 1}, botwire.WarehouseRow{Object: 410, Count: 4}
	tests := []struct {
		name string
		with withdrawSetup
		poor int32 // the adena left once the trip is over, when not 0
		look bool
		want []botwire.WarehouseRow
	}{
		{name: "an unseen warehouse is looked at first", with: withdrawSetup{noLook: true, carried: carried}, look: true, want: []botwire.WarehouseRow{rowScroll, rowParts}},
		{name: "a seen warehouse is not", with: withdrawSetup{carried: carried}, want: []botwire.WarehouseRow{rowScroll, rowParts}},
		{name: "the adena left pays the fee of one row", with: withdrawSetup{noLook: true, carried: carried}, poor: 40, look: true, want: []botwire.WarehouseRow{rowScroll}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := projectTrip(t, tt.with, nil)
			if tt.poor != 0 {
				s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: adena(tt.poor)}}})
			}
			var f botclient.Sent
			if tt.look {
				f = s.looksThenDeposits(nil, deposit)
			} else {
				f = s.deposits(deposit)
			}
			depositWant(t, f, tt.want...)
		})
	}
}

// scrollGone has the project's scroll leave the bag, as a trade or a drop would.
func (s *spec) scrollGone() {
	s.t.Helper()
	gone := projectCarriedScroll
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: gone}}})
}

// Features: project, warehouse.
//
// A project whose scroll is neither carried nor in the private warehouse the
// bot has seen ends ("scroll lost"), and its recipe may start again; while
// the scroll is stored, or the warehouse unseen, the project stays open.
func TestSpecProjectScrollLost(t *testing.T) {
	tests := []struct {
		name string
		with withdrawSetup
		lost bool
	}{
		{name: "stored", with: withdrawSetup{stored: []botclient.WarehouseItem{projectStoredScroll}}},
		{name: "nowhere", with: withdrawSetup{}, lost: true},
		{name: "the warehouse unseen", with: withdrawSetup{noLook: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.with.carried = []botclient.Item{projectCarriedScroll}
			s := projectTrip(t, tt.with, nil)
			if s.d.Bot().Status().Project == nil {
				t.Fatal("no project before the scroll is gone")
			}
			s.scrollGone()
			s.framesFor(10 * time.Second)
			open := s.d.Bot().Status().Project != nil
			if open == tt.lost {
				t.Fatalf("project open %v, want it lost: %v", open, tt.lost)
			}
		})
	}
}

// Features: project, warehouse, market.
//
// A project whose stock covers its chain, in the private warehouse and the bag
// together, is withdrawn at the keeper once a workshop of the board lists
// every step of the chain, or every step but the scroll's own recipe where the
// workshop could register the scroll (a hand-over names it): the scroll and the
// stored materials the bag lacks, each stack's count cut to what the chain
// takes. With no such workshop it
// waits complete in the warehouse and the bot goes back to its spot.
func TestSpecProjectWithdraws(t *testing.T) {
	stored := []botclient.WarehouseItem{projectStoredScroll, projectStoredParts}
	both := projectWorkshop(5, botclient.ProjectRecipe, botclient.ProjectMidRcp)
	tests := []struct {
		name     string
		carried  []botclient.Item
		workshop *botclient.MarketListing
		heavy    bool
		want     []botwire.WarehouseRow
	}{
		{name: "a workshop lists the steps", workshop: both, want: []botwire.WarehouseRow{{Object: 920, Count: 1}, {Object: 921, Count: 7}}},
		{name: "the bag's parts first", workshop: both, carried: []botclient.Item{projectCarriedParts}, want: []botwire.WarehouseRow{{Object: 920, Count: 1}, {Object: 921, Count: 3}}},
		// The parts weigh 100 each of a limit of 1000: the chain's seven would put
		// the bot in the half-speed band, its first step's six would not.
		{name: "the half-speed band splits it by steps", workshop: both, heavy: true, want: []botwire.WarehouseRow{{Object: 920, Count: 1}, {Object: 921, Count: 6}}},
		{name: "no workshop lists them"},
		// The scroll's own recipe is registered by the workshop that takes the
		// scroll (a hand-over), so a workshop that lists the other step and could
		// register it is enough.
		{name: "a workshop that lists the middle step and could register the scroll", workshop: projectWorkshop(3, botclient.ProjectMidRcp), want: []botwire.WarehouseRow{{Object: 920, Count: 1}, {Object: 921, Count: 7}}},
		{name: "a workshop of the middle step too low to register the scroll", workshop: projectWorkshop(2, botclient.ProjectMidRcp)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			with := withdrawSetup{stored: stored, carried: append([]botclient.Item{projectCarriedScroll}, tt.carried...)}
			if tt.heavy {
				with.self = func(self *botclient.UserInfo) { self.MaxLoad = 1000 }
				with.edit = func(cfg *botclient.BrainConfig) {
					botclient.SetWeights(cfg.Travel, map[int32]int32{botclient.ProjectPart: 100})
				}
			}
			s := projectTrip(t, with, tt.workshop)
			s.scrollGone()
			if tt.want == nil {
				for _, f := range s.played(5 * time.Minute) {
					if f.Rule == "warehouse" {
						t.Fatalf("the warehouse rule wrote %x with no workshop to order at", f.Frame)
					}
				}
				if s.d.Bot().Status().Project == nil {
					t.Fatal("project ended")
				}
				return
			}
			withdrawWant(t, s.withdrawsFrom(stored...), tt.want...)
		})
	}
}

// The scroll sale specs' cast: the scripted workshop that buys the scroll, its
// listing's place, and the scroll's object.
const (
	scrollSaleWorkshop int32 = 0x10000f10
	scrollSaleOther    int32 = 0x10000f11
	scrollSaleObj      int32 = 0x30000f10
)

// scrollSaleBot is a bot with the scroll sale on that carries the Artisan's
// Sword's scroll and lands by gatekeeper in the board's town at saleAt, the
// workshops of listings on the board and the post made: it returns the bot, its
// board and its log. Its project option is off, so the scroll is no project's.
func scrollSaleBot(t *testing.T, edit func(*botclient.BrainConfig, *botclient.StoreRegistry), listings ...botclient.MarketListing) (*logged, *botclient.StoreRegistry) {
	t.Helper()
	cfg := supplyConfig(t)
	botclient.SetSaleRecipes(cfg.Travel)
	cfg.Persona.Project = botclient.DefaultProjectPolicy()
	cfg.Persona.Project.Enabled = false
	board := botclient.NewStoreRegistry([]botclient.Point{saleAt}, nil, 5, 150)
	for i, l := range listings {
		botclient.BoardPublish(t, board, botclient.Point{X: saleAt.X + int32(i)*200}, l, specStart)
	}
	cfg.Market = board
	if edit != nil {
		edit(&cfg, board)
	}
	l := newLogged(t, cfg)
	l.arrivesByGatekeeper(itemGained(scrollSaleObj, botclient.SaleScroll, 1))
	l.framesFor(20 * time.Second) // lands and posts its sale
	return l, board
}

// Features: market, supplytrip, project.
//
// A bot that carries a recipe scroll it keeps for a sale posts it on landing in
// a board town, naming the workshops of the town that may buy it: a listed
// workshop whose Create Item is at most one below the recipe's and lists no
// row of it, or a workshop of the roster, out of its store, whose book lacks
// it and that does not skip it. No post names one that cannot take it, and with
// the option off none is made. The post asks the scroll's reference price.
func TestSpecScrollSalePosts(t *testing.T) {
	workshop := func(level int32, recipes ...int32) botclient.MarketListing {
		return botclient.ProjectBoardWorkshop(scrollSaleWorkshop, level, recipes...)
	}
	roster := func(level int32, skip []int32, book ...int32) func(*botclient.BrainConfig, *botclient.StoreRegistry) {
		return func(_ *botclient.BrainConfig, r *botclient.StoreRegistry) {
			botclient.BoardRoster(r, scrollSaleWorkshop, level, skip, book...)
		}
	}
	tests := []struct {
		name     string
		edit     func(*botclient.BrainConfig, *botclient.StoreRegistry)
		listings []botclient.MarketListing
		away     bool // the one named has no listing in town
		want     bool
	}{
		{name: "a workshop one level below the recipe", listings: []botclient.MarketListing{workshop(botclient.SaleRecipeLvl - 1)}, want: true},
		{name: "a workshop at its level", listings: []botclient.MarketListing{workshop(botclient.SaleRecipeLvl)}, want: true},
		{name: "a workshop two levels below", listings: []botclient.MarketListing{workshop(botclient.SaleRecipeLvl - 2)}},
		{name: "a store with no craft level", listings: []botclient.MarketListing{workshop(0)}},
		{name: "a workshop that lists the recipe", listings: []botclient.MarketListing{workshop(botclient.SaleRecipeLvl, botclient.ProjectArtisanRcp)}},
		{name: "no workshop", want: false},
		{
			name: "the option off", listings: []botclient.MarketListing{workshop(botclient.SaleRecipeLvl)},
			edit: func(cfg *botclient.BrainConfig, _ *botclient.StoreRegistry) { cfg.Persona.Project.SellScrolls = false },
		},
		{name: "a rostered workshop out of its store", edit: roster(botclient.SaleRecipeLvl, nil, botclient.ProjectRecipe), away: true, want: true},
		{name: "a rostered workshop that knows the recipe", edit: roster(botclient.SaleRecipeLvl, nil, botclient.ProjectArtisanRcp)},
		{name: "a rostered workshop that skips the scroll", edit: roster(botclient.SaleRecipeLvl, []int32{botclient.SaleScroll}, botclient.ProjectRecipe)},
		{name: "a rostered workshop two levels below", edit: roster(botclient.SaleRecipeLvl-2, nil, botclient.ProjectRecipe)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, board := scrollSaleBot(t, tt.edit, tt.listings...)
			posts := l.records("recipe scroll sale posted")
			states := board.HandoverStates(l.now)
			if !tt.want {
				if len(posts) != 0 || len(states) != 0 {
					t.Fatalf("posts %v board %v, want none", posts, states)
				}
				return
			}
			if len(posts) != 1 || len(states) != 1 || states[0] != "posted" {
				t.Fatalf("posts %v board %v, want one post", posts, states)
			}
			if p := posts[0]; p["price"] != float64(botclient.SalePrice) || p["owners"] != float64(1) || p["away"] != tt.away || p["scroll"] != float64(botclient.SaleScroll) {
				t.Fatalf("post %v, want the scroll at its reference price to one workshop, away %v", p, tt.away)
			}
		})
	}
}

// Features: market, supplytrip, project.
//
// A scroll that a workshop of the town wants on the board sells to the
// workshops whose want is the highest, at its price, not the reference price.
func TestSpecScrollSaleWant(t *testing.T) {
	const want int32 = 60000
	l, board := scrollSaleBot(t, func(_ *botclient.BrainConfig, r *botclient.StoreRegistry) {
		botclient.BoardWant(r, scrollSaleOther, botclient.SaleScroll, 1, int64(want), specStart)
		botclient.BoardWant(r, scrollSaleWorkshop, botclient.SaleScroll, 1, int64(want)-1000, specStart)
	},
		botclient.ProjectBoardWorkshop(scrollSaleWorkshop, botclient.SaleRecipeLvl),
		botclient.ProjectBoardWorkshop(scrollSaleOther, botclient.SaleRecipeLvl))
	posts := l.records("recipe scroll sale posted")
	if len(posts) != 1 || posts[0]["price"] != float64(want) || posts[0]["owners"] != float64(1) {
		t.Fatalf("posts %v board %v, want one post at %d to the workshop that wants most", posts, board.HandoverStates(l.now), want)
	}
	// Only the workshop whose want is highest may claim it.
	if board.StandReady(selfID, scrollSaleWorkshop, saleAt, l.now) {
		t.Fatal("the workshop with the lower want claimed the post")
	}
	if !board.StandReady(selfID, scrollSaleOther, saleAt, l.now) {
		t.Fatal("the workshop with the highest want could not claim the post")
	}
}

// Features: market, supplytrip, project.
//
// A post that names a workshop with a listing in town waits HandoverPostTTL
// for a claim; one that names a workshop only the roster knows, out of its
// store, waits SaleRosterTTL, the time to come home and claim it.
func TestSpecScrollSalePostWaits(t *testing.T) {
	tests := []struct {
		name string
		edit func(*botclient.BrainConfig, *botclient.StoreRegistry)
		list []botclient.MarketListing
		ttl  time.Duration
	}{
		{name: "a listed workshop", list: []botclient.MarketListing{botclient.ProjectBoardWorkshop(scrollSaleWorkshop, botclient.SaleRecipeLvl)}, ttl: botclient.HandoverPostTTL},
		{
			name: "a rostered workshop", ttl: botclient.SaleRosterTTL,
			edit: func(_ *botclient.BrainConfig, r *botclient.StoreRegistry) {
				botclient.BoardRoster(r, scrollSaleWorkshop, botclient.SaleRecipeLvl, nil, botclient.ProjectRecipe)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, board := scrollSaleBot(t, tt.edit, tt.list...)
			if st := board.HandoverStates(l.now); len(st) != 1 || st[0] != "posted" {
				t.Fatalf("board %v, want the post", st)
			}
			l.framesFor(tt.ttl - time.Minute)
			if st := board.HandoverStates(l.now); len(st) != 1 {
				t.Fatalf("board %v a minute before the post's %s, want it posted", st, tt.ttl)
			}
			l.framesFor(2 * time.Minute)
			if st := board.HandoverStates(l.now); len(st) != 0 {
				t.Fatalf("board %v past the post's %s, want it expired", st, tt.ttl)
			}
		})
	}
}

// scrollSaleReady is scrollSaleBot with the workshop that claimed the post
// standing ready in sight at the landing, and the bot's one trade request to it
// played.
func scrollSaleReady(t *testing.T) (*logged, *botclient.StoreRegistry) {
	t.Helper()
	l, board := scrollSaleBot(t, nil, botclient.ProjectBoardWorkshop(scrollSaleWorkshop, botclient.SaleRecipeLvl))
	if !board.StandReady(selfID, scrollSaleWorkshop, saleAt, l.now) {
		t.Fatal("the workshop could not claim the sale")
	}
	l.feed(botclient.CharInfo{ObjectID: scrollSaleWorkshop, Name: "workshop", Pos: saleAt, RunSpeed: 100, Running: true})
	l.want(time.Minute, handRule, botwire.ClientTradeRequest{ObjectID: scrollSaleWorkshop})
	l.feed(botclient.TradeStart{PartnerID: scrollSaleWorkshop, Items: []botclient.TradeItem{{ObjectID: scrollSaleObj, TemplateID: botclient.SaleScroll, Count: 1}}})
	return l, board
}

// Features: trade, market, supplytrip, project.
//
// The bot sells its scroll to the workshop that claimed its post: one trade
// request, then it waits for the workshop's price row (one adena row of at
// least the post's price), adds the scroll, confirms after the workshop, and
// the trade's end marks the sale done on the board and the scroll gone.
func TestSpecScrollSaleTrade(t *testing.T) {
	l, board := scrollSaleReady(t)
	scroll := botclient.TradeItem{ObjectID: scrollSaleObj, TemplateID: botclient.SaleScroll, Count: 1}
	l.tradeQuiet(10 * time.Second) // the price row comes first
	l.feed(botclient.TradeOtherAdd{Item: salePrice(botclient.SalePrice + 1000)})
	l.want(10*time.Second, "prompt", botwire.ClientAddTradeItem{ObjectID: scrollSaleObj, Count: 1})
	l.feed(botclient.TradeOwnAdd{Item: scroll})
	l.tradeQuiet(10 * time.Second) // the workshop confirms first
	l.feed(botclient.TradePressOtherOk{})
	l.want(10*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
	l.feed(botclient.TradePressOwnOk{}, botclient.SendTradeDone{Success: true}, botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: scrollSaleObj, TemplateID: botclient.SaleScroll, Count: 1}},
	}})
	if st := board.HandoverStates(l.now); len(st) != 1 || st[0] != "done" {
		t.Fatalf("board %v, want the sale done", st)
	}
	l.tradeQuiet(2 * time.Minute) // no second request
}

// Features: trade, market, supplytrip, project.
//
// The bot cancels a scroll sale whose price is not the post's: a price row
// below it, the price in two rows, or another item for the scroll.
func TestSpecScrollSaleTradeCancels(t *testing.T) {
	for _, tt := range []struct {
		name string
		rows []botclient.TradeItem
	}{
		{"a price short of the post's", []botclient.TradeItem{salePrice(botclient.SalePrice - 1)}},
		{"the price in two rows", []botclient.TradeItem{salePrice(botclient.SalePrice), salePrice(1)}},
		{"another item for the scroll", []botclient.TradeItem{{ObjectID: 901, TemplateID: 1, Count: 1}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, _ := scrollSaleReady(t)
			for _, row := range tt.rows {
				l.feed(botclient.TradeOtherAdd{Item: row})
			}
			l.wantsCancel(10 * time.Second)
		})
	}
}

// Features: shop, project, market.
//
// The grocer's sale leaves out what the bot keeps for a recipe: an open
// project's scroll and parts, and a recipe scroll it keeps for a sale (the
// reference price the scroll sale asks); only the junk beside them is sold.
// The same scroll with the sale off is junk like any other.
func TestSpecShopKeepsForRecipes(t *testing.T) {
	junked := junk(6)
	saleScroll := botclient.Item{ObjectID: scrollSaleObj, TemplateID: botclient.SaleScroll, Count: 1}
	tests := []struct {
		name    string
		edit    func(*botclient.BrainConfig)
		carried []botclient.Item // listed beside the junk
		sold    bool             // carried is sold with the junk
		project bool             // the project opens
	}{
		{
			name: "the project's scroll and parts", carried: []botclient.Item{projectCarriedScroll, projectCarriedParts}, project: true,
			edit: func(cfg *botclient.BrainConfig) {
				cfg.Travel = botclient.ProjectTownTravel()
				cfg.Persona.Project = botclient.DefaultProjectPolicy()
				cfg.Persona.Project.SellScrolls = false
			},
		},
		{
			name: "a scroll kept for a sale", carried: []botclient.Item{saleScroll},
			edit: func(cfg *botclient.BrainConfig) {
				botclient.SetSaleRecipes(cfg.Travel)
				cfg.Persona.Project = botclient.DefaultProjectPolicy()
				cfg.Persona.Project.Enabled = false
			},
		},
		{
			name: "the scroll with the sale off", carried: []botclient.Item{saleScroll}, sold: true,
			edit: func(cfg *botclient.BrainConfig) {
				botclient.SetSaleRecipes(cfg.Travel)
				cfg.Persona.Project = botclient.DefaultProjectPolicy()
				cfg.Persona.Project.Enabled, cfg.Persona.Project.SellScrolls = false, false
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := shopConfig(t)
			tt.edit(&cfg)
			botclient.AddShops(cfg.Travel, map[int32][]botclient.Point{grocerNPC: {grocerSpawn}}, grocerBuyList)
			listed := append(slices.Clone(tt.carried), junked...)
			sold := junked
			if tt.sold {
				sold = listed
			}
			s := newSpec(t, cfg)
			s.enter(me(botclient.ClassHumanMystic, 15, 0), carrying(append([]botclient.Item{adena(5000), potions(20), spirits(100)}, listed...)...), grocerInSight)
			s.sells(listed, sold)
			if open := s.d.Bot().Status().Project != nil; open != tt.project {
				t.Fatalf("project open %v, want %v", open, tt.project)
			}
		})
	}
}
