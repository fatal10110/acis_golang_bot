package botclient_test

// The hand-over's specs (docs/new-brain.md section 2, package trade, rule
// handover; docs/crafter-market.md 7.4, docs/demand-hunts.md DH6): a bot that
// hands something to another bot through a post on the market board and a
// trade, in its two roles. The second party is scripted: the specs post and
// claim on the shared board through its registry, and feed the events the
// server sends for the party's trade.
//
// The crafter's role is a workshop in its town spell's sessions step that
// claims a customer's recipe hand-over; the customer is scripted (the board's
// post, its request, its scroll row). The customer's role is a bot that holds
// an item a buyer demands (a customer sale, DH6); the buyer is scripted. The
// project's own post (a bot's open project) and the scroll sale's post are
// the workshop and project specs' (spec_project_test.go).
//
// Pacing: one trade request per claim, one add and one confirm a side
// (handover.go); the suite's limits check runs over every frame.

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The crafter specs' cast: the customer that posts, the exempt stranger that
// asks for a trade while the workshop is claimed, the scroll the customer
// hands and its object.
const (
	handCustomer int32 = 0x10000555
	handStranger int32 = 0x10000556
	handScrollID int32 = 0x30000f01
	handProduct  int32 = 0x30000f02
	handRule           = "handover"
)

// handScroll is the row the customer adds: the scroll that teaches the helm's
// recipe, which the workshop's book lacks.
var handScroll = botclient.TradeItem{ObjectID: handScrollID, TemplateID: botclient.WorkshopHelmScroll, Count: 1}

// handCrafter is a workshop on its town spell's sessions step over board reg,
// the helm's recipe unknown, with no keeper to look at and nothing to craft,
// so the sessions start at once. The customer is in sight beside it. It
// carries items.
func handCrafter(t *testing.T, reg *botclient.StoreRegistry, edit func(*botclient.BrainConfig), items ...botclient.Item) *logged {
	t.Helper()
	cfg := workshopConfig(nil)
	cfg.Market, cfg.Stores = reg, reg
	cfg.Persona.Trade.Exempt = func(_ *botclient.World, id int32) bool { return id == handStranger }
	if edit != nil {
		edit(&cfg)
	}
	book := []botclient.Event{
		botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{botclient.WorkshopSwordRcp}},
		botclient.RecipeBookItemList{MaxMP: 100},
	}
	l := newLogged(t, cfg)
	l.skipsUndecoded = true
	l.enter(workshopBurst(book, items,
		botclient.CharInfo{ObjectID: handCustomer, Name: "customer", Pos: botclient.Point{X: 30}, RunSpeed: 100, Running: true},
		botclient.CharInfo{ObjectID: handStranger, Name: "stranger", Pos: botclient.Point{X: 40}, RunSpeed: 100, Running: true})...)
	return l
}

// handBoard is a board of one town at the origin.
func handBoard() *botclient.StoreRegistry {
	return botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150)
}

// raw plays the bot on for d and returns the frames it wrote, as bytes, with
// the rule of each: for the frames the suite has no decoder for (a store
// session's).
func (s *spec) raw(d time.Duration) []botclient.Sent {
	s.t.Helper()
	sent, err := s.d.PlayUntil(s.now.Add(d))
	if err != nil {
		s.t.Fatalf("play: %v", err)
	}
	s.now = s.now.Add(d)
	out := append(s.sent, sent...)
	s.sent = nil
	return out
}

// opensWorkshop reports whether frames hold the opening of a workshop (action
// 37), and the rule that wrote it.
func opensWorkshop(frames []botclient.Sent) (string, bool) {
	open := botwire.EncodeRequestActionUse(botwire.ActionDwarvenManufacture)
	for _, f := range frames {
		if bytes.Equal(f.Frame, open) {
			return f.Rule, true
		}
	}
	return "", false
}

// quitsWorkshop reports whether frames hold the workshop's manage quit, and
// the rule that wrote it.
func quitsWorkshop(frames []botclient.Sent) (string, bool) {
	quit := botwire.EncodeRequestRecipeShopManageQuit()
	for _, f := range frames {
		if bytes.Equal(f.Frame, quit) {
			return f.Rule, true
		}
	}
	return "", false
}

// Features: trade, workshop, market, store.
//
// A workshop in its sessions step claims a customer's hand-over that names it
// and that it could register the scroll of: the board shows it claimed and
// then ready, and the workshop opens no store while the claim holds it (the
// store row of the hand-over). A post it cannot take stays posted: one naming
// another crafter, one for a recipe it knows, one for a recipe above its
// Create Item.
func TestSpecHandoverCrafterClaims(t *testing.T) {
	for _, tt := range []struct {
		name    string
		recipe  int32
		crafter int32
		claim   bool
	}{
		{"a recipe it can register", botclient.WorkshopHelmRcp, selfID, true},
		{"a post naming another crafter", botclient.WorkshopHelmRcp, handStranger, false},
		{"a recipe it knows", botclient.WorkshopSwordRcp, selfID, false},
		{"a recipe above its Create Item", botclient.HandoverShieldRcp, selfID, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reg := handBoard()
			reg.PostHandoverFor(handCustomer, tt.recipe, 0, []int32{tt.crafter}, 0, botclient.HandoverPostTTL, specStart)
			l := handCrafter(t, reg, nil)
			frames := l.raw(time.Minute)
			if got := reg.HandoverStates(l.now); len(got) != 1 || (got[0] == "ready") != tt.claim || (got[0] == "posted") == tt.claim {
				t.Fatalf("board %v, want a claim %v", got, tt.claim)
			}
			rule, opened := opensWorkshop(frames)
			if opened == tt.claim {
				t.Fatalf("workshop opened by rule %q: %v, want %v", rule, opened, !tt.claim)
			}
		})
	}
}

// Features: trade, workshop, market, store.
//
// A claimed workshop stands ready for the customer for two minutes and opens
// no store meanwhile; past them it goes back to its sessions and opens one
// (rule store), the claim standing until the board's window ends.
func TestSpecHandoverCrafterWaits(t *testing.T) {
	reg := handBoard()
	reg.PostHandoverFor(handCustomer, botclient.WorkshopHelmRcp, 0, []int32{selfID}, 0, botclient.HandoverPostTTL, specStart)
	l := handCrafter(t, reg, nil)
	if _, opened := opensWorkshop(l.raw(time.Minute + 50*time.Second)); opened {
		t.Fatal("workshop opened within the wait")
	}
	rule, opened := opensWorkshop(l.raw(time.Minute))
	if !opened || rule != "store" {
		t.Fatalf("workshop opened %v by rule %q after the wait, want store", opened, rule)
	}
	if st := reg.HandoverStates(l.now); len(st) != 1 || st[0] != "ready" {
		t.Fatalf("board %v, want the claim standing", st)
	}
}

// Features: trade, workshop, market, store.
//
// A claim made while a workshop store is open ends the session: rule store
// writes the manage quit at once, and the workshop stands ready for the
// customer instead.
func TestSpecHandoverClaimEndsTheStore(t *testing.T) {
	reg := handBoard()
	l := handCrafter(t, reg, nil)
	if _, opened := opensWorkshop(l.raw(5 * time.Second)); !opened {
		t.Fatal("workshop did not open its store")
	}
	l.feed(botclient.RecipeShopManageList{OwnerID: selfID, Adena: 1000, Dwarven: true, Book: []botwire.WorkshopRecipe{{RecipeID: botclient.WorkshopSwordRcp, Index: 1}}})
	l.raw(5 * time.Second)
	open := me(botclient.DwarvenFighterID, 20, 0)
	open.StoreType = 5
	l.feed(open, botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting})
	l.raw(10 * time.Second)
	if st := reg.HandoverStates(l.now); len(st) != 0 {
		t.Fatalf("board %v before the post", st)
	}

	reg.PostHandoverFor(handCustomer, botclient.WorkshopHelmRcp, 0, []int32{selfID}, 0, botclient.HandoverPostTTL, l.now)
	frames := l.raw(5 * time.Second)
	if rule, quit := quitsWorkshop(frames); !quit || rule != "store" {
		t.Fatalf("quit %v by rule %q, want the store rule's", quit, rule)
	}
	if st := reg.HandoverStates(l.now); len(st) != 1 || st[0] != "claimed" {
		t.Fatalf("board %v, want claimed while the store closes", st)
	}
	closed := me(botclient.DwarvenFighterID, 20, 0)
	l.feed(closed, botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitStanding})
	if _, opened := opensWorkshop(l.raw(time.Minute)); opened {
		t.Fatal("workshop opened a store while claimed")
	}
	if st := reg.HandoverStates(l.now); len(st) != 1 || st[0] != "ready" {
		t.Fatalf("board %v, want ready once the store is closed", st)
	}
}

// handoverReady plays a crafter (carrying items) claimed by the customer's post
// to standing ready.
func handoverReady(t *testing.T, edit func(*botclient.BrainConfig), items ...botclient.Item) (*logged, *botclient.StoreRegistry) {
	t.Helper()
	reg := handBoard()
	reg.PostHandoverFor(handCustomer, botclient.WorkshopHelmRcp, 0, []int32{selfID}, 0, botclient.HandoverPostTTL, specStart)
	l := handCrafter(t, reg, edit, items...)
	l.raw(10 * time.Second)
	if st := reg.HandoverStates(l.now); len(st) != 1 || st[0] != "ready" {
		t.Fatalf("board %v, want ready", st)
	}
	return l, reg
}

// handoverOpen has the customer ask the crafter for the trade, which it
// accepts, and the trade open with nothing in it.
func (s *spec) handoverOpen() {
	s.t.Helper()
	s.feed(botclient.SendTradeRequest{SenderID: handCustomer})
	s.want(10*time.Second, "prompt", botwire.ClientAnswerTradeRequest{Accept: true})
	s.feed(botclient.TradeStart{PartnerID: handCustomer})
}

// Features: trade, workshop, market.
//
// A workshop claimed by a customer accepts that customer's request, even
// with nothing to sell, and no other's: an exempt stranger's request is
// declined while the claim holds (it would make the customer's one request
// fail). The workshop adds nothing, confirms once the customer's scroll is in
// its window and the customer in range, and the trade's end marks the board
// done and the scroll received.
func TestSpecHandoverCrafterTrade(t *testing.T) {
	l, reg := handoverReady(t, nil)
	l.feed(botclient.SendTradeRequest{SenderID: handStranger})
	l.want(10*time.Second, "prompt", botwire.ClientAnswerTradeRequest{})
	l.handoverOpen()
	l.tradeQuiet(20 * time.Second) // it offers nothing, and no scroll is in yet
	l.feed(botclient.TradeOtherAdd{Item: handScroll})
	l.want(10*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
	l.tradeQuiet(20 * time.Second) // one confirm
	l.feed(botclient.TradePressOwnOk{}, botclient.TradePressOtherOk{})
	l.feed(botclient.SendTradeDone{Success: true})
	rec := l.record("recipe hand-over scroll received")
	if rec["recipe"] != float64(botclient.WorkshopHelmRcp) {
		t.Fatalf("received record %v, want the helm's recipe", rec)
	}
	if st := reg.HandoverStates(l.now); len(st) != 1 || st[0] != "done" {
		t.Fatalf("board %v, want done", st)
	}
}

// Features: trade, workshop, market.
//
// The workshop cancels a hand-over trade that is not the one it claimed: a
// second row, another item, a count other than one, a fight, a trade open
// past the persona's Timeout; and it confirms none while the customer stands
// out of range.
func TestSpecHandoverCrafterCancels(t *testing.T) {
	other := handScroll
	other.TemplateID = botclient.WorkshopShieldScroll
	two := handScroll
	two.Count = 2
	extra := handScroll
	extra.ObjectID++
	for _, tt := range []struct {
		name string
		play func(l *logged)
	}{
		{"another item", func(l *logged) { l.feed(botclient.TradeOtherAdd{Item: other}) }},
		{"two scrolls", func(l *logged) { l.feed(botclient.TradeOtherAdd{Item: two}) }},
		{"a second row", func(l *logged) {
			l.feed(botclient.TradeOtherAdd{Item: handScroll}, botclient.TradeOtherAdd{Item: extra})
		}},
		{"a fight", func(l *logged) {
			l.feed(botclient.TradeOtherAdd{Item: handScroll}, botclient.AutoAttackStart{ObjectID: selfID})
		}},
		{"an offer of the crafter's own", func(l *logged) {
			l.feed(botclient.TradeOwnAdd{Item: botclient.TradeItem{ObjectID: 1, TemplateID: 57, Count: 5}})
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, _ := handoverReady(t, nil)
			l.handoverOpen()
			tt.play(l)
			l.wantsCancel(10 * time.Second)
		})
	}
	t.Run("past the timeout", func(t *testing.T) {
		l, _ := handoverReady(t, func(c *botclient.BrainConfig) { c.Persona.Trade.Timeout = 30 * time.Second })
		l.handoverOpen()
		opened := l.now
		l.tradeQuiet(opened.Add(29 * time.Second).Sub(l.now))
		l.wantsCancel(5 * time.Second)
	})
	t.Run("the customer out of range", func(t *testing.T) {
		l, _ := handoverReady(t, nil)
		l.feed(botclient.TeleportToLocation{ObjectID: handCustomer, Pos: botclient.Point{X: 300}})
		l.handoverOpen()
		l.feed(botclient.TradeOtherAdd{Item: handScroll})
		l.tradeQuiet(30 * time.Second)
		l.feed(botclient.TeleportToLocation{ObjectID: handCustomer, Pos: botclient.Point{X: 30}})
		l.want(10*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
	})
}

// Features: trade, workshop, market.
//
// A hand-over trade the server does not settle leaves the claim standing: the
// customer may ask again, and the workshop accepts and takes the scroll as
// before.
func TestSpecHandoverCrafterRetried(t *testing.T) {
	l, reg := handoverReady(t, nil)
	l.handoverOpen()
	l.feed(botclient.TradeOtherAdd{Item: handScroll})
	l.want(10*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
	l.feed(botclient.SendTradeDone{Success: false})
	if st := reg.HandoverStates(l.now); len(st) != 1 || st[0] != "ready" {
		t.Fatalf("board %v, want ready after a failed trade", st)
	}
	l.handoverOpen()
	l.feed(botclient.TradeOtherAdd{Item: handScroll})
	l.want(10*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
}

// Features: trade, workshop, market.
//
// A claim the customer never trades on ends when the board drops it: the
// workshop records the claim over, untraded, and the give-up.
func TestSpecHandoverCrafterClaimExpires(t *testing.T) {
	l, reg := handoverReady(t, nil)
	l.raw(11 * time.Minute)
	if st := reg.HandoverStates(l.now); len(st) != 0 {
		t.Fatalf("board %v, want the hand-over gone", st)
	}
	rec := l.record("recipe hand-over claim over")
	if rec["traded"] != false {
		t.Fatalf("claim over record %v, want untraded", rec)
	}
	gave := l.record("errand: gave up")
	if gave["errand"] != "handover" || gave["step"] != "claim" {
		t.Fatalf("give-up record %v, want a hand-over claim give-up", gave)
	}
}

// The customer sale's cast (DH6): the buyer that demands the hide at a price,
// the hide and its stack, and where the supply trip lands.
const (
	saleBuyer int32 = 0x10000007
	saleHide  int32 = 1864
	saleHeld  int32 = 0x30000031
	salePays  int32 = 1000
)

// saleRow is the stack in the trade window's list.
var saleRow = botclient.TradeItem{ObjectID: saleHeld, TemplateID: saleHide, Count: 1}

// saleAt is where the buyer stands ready: the supply trip's landing.
var saleAt = botclient.Point{X: botclient.TravelDest}

// salePosted is a bot that landed in a board town holding the hide the
// scripted buyer demands at salePays: its customer sale is posted, nobody
// has claimed it.
func salePosted(t *testing.T) (*logged, *botclient.StoreRegistry) {
	t.Helper()
	market := botclient.NewStoreRegistry([]botclient.Point{saleAt}, nil, 5, 150)
	market.DemandPays(saleBuyer, saleHide, int64(salePays))
	cfg := supplyConfig(t)
	cfg.Market = market
	l := newLogged(t, cfg)
	l.arrivesByGatekeeper(itemGained(saleHeld, saleHide, 1))
	l.framesFor(20 * time.Second) // lands and posts its sale
	if st := market.HandoverStates(l.now); len(st) != 1 || st[0] != "posted" {
		t.Fatalf("board %v, want the sale posted: %s", st, l.log.String())
	}
	return l, market
}

// claimedAt has the scripted buyer claim the posted sale and stand ready at at.
func (s *spec) claimedAt(market *botclient.StoreRegistry, at botclient.Point) {
	s.t.Helper()
	if !market.StandReady(selfID, saleBuyer, at, s.now) {
		s.t.Fatal("the buyer could not claim the sale")
	}
}

// buyerSeen is the buyer coming into sight at at.
func buyerSeen(at botclient.Point) botclient.CharInfo {
	return botclient.CharInfo{ObjectID: saleBuyer, Name: "buyer", Pos: at, RunSpeed: 100, Running: true}
}

// saleHolder is salePosted with the buyer's claim, the buyer standing ready
// in sight at the holder's landing.
func saleHolder(t *testing.T) (*logged, *botclient.StoreRegistry) {
	t.Helper()
	l, market := salePosted(t)
	l.claimedAt(market, saleAt)
	l.feed(buyerSeen(saleAt))
	return l, market
}

// requests plays the holder on to its one trade request to the buyer.
func (s *spec) requests() {
	s.t.Helper()
	s.want(time.Minute, handRule, botwire.ClientTradeRequest{ObjectID: saleBuyer})
}

// saleOpen is the buyer's window with the hide listed.
func (s *spec) saleOpen() {
	s.t.Helper()
	s.feed(botclient.TradeStart{PartnerID: saleBuyer, Items: []botclient.TradeItem{saleRow}})
}

// salePrice is the buyer's adena row of count.
func salePrice(count int32) botclient.TradeItem {
	return botclient.TradeItem{ObjectID: 900, TemplateID: 57, Count: count}
}

// Features: trade, market, supplytrip.
//
// A holder sells the hide to the buyer that claimed its post: it sends the one
// trade request, adds nothing until the buyer's price row is in (one adena
// row of at least the price), adds the one hide, confirms only after the
// buyer did, and the trade's end marks the sale done on the board.
func TestSpecHandoverSaleHolder(t *testing.T) {
	l, market := saleHolder(t)
	l.requests()
	l.tradeQuiet(10 * time.Second) // one request, awaiting the window
	l.saleOpen()
	l.tradeQuiet(10 * time.Second) // the price row comes first
	l.feed(botclient.TradeOtherAdd{Item: salePrice(salePays)})
	l.want(10*time.Second, "prompt", botwire.ClientAddTradeItem{ObjectID: saleHeld, Count: 1})
	l.feed(botclient.TradeOwnAdd{Item: saleRow})
	l.tradeQuiet(10 * time.Second) // the holder confirms last
	l.feed(botclient.TradePressOtherOk{})
	l.want(10*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
	l.tradeQuiet(10 * time.Second)
	l.feed(botclient.TradePressOwnOk{}, botclient.SendTradeDone{Success: true})
	rec := l.record("demand: item sold")
	if rec["item"] != float64(saleHide) || rec["price"] != float64(salePays) || rec["customer"] != float64(saleBuyer) {
		t.Fatalf("sold record %v, want the hide to the buyer at its price", rec)
	}
	if st := market.HandoverStates(l.now); len(st) != 1 || st[0] != "done" {
		t.Fatalf("board %v, want done", st)
	}
	l.tradeQuiet(2 * time.Minute) // no second request
}

// Features: trade, market, supplytrip.
//
// A holder cancels a sale trade that is not the one it posted: a price below
// the post's, the price in two rows or another item, the buyer's confirm before
// the hide is in, the hide not on offer, a fight; and it confirms none with
// the buyer out of range.
func TestSpecHandoverSaleCancels(t *testing.T) {
	for _, tt := range []struct {
		name string
		play func(l *logged)
	}{
		{"a price short of the post's", func(l *logged) { l.saleOpen(); l.feed(botclient.TradeOtherAdd{Item: salePrice(salePays - 1)}) }},
		{"the price in two rows", func(l *logged) {
			l.saleOpen()
			l.feed(botclient.TradeOtherAdd{Item: salePrice(salePays)}, botclient.TradeOtherAdd{Item: salePrice(1)})
		}},
		{"another item for the hide", func(l *logged) {
			l.saleOpen()
			l.feed(botclient.TradeOtherAdd{Item: botclient.TradeItem{ObjectID: 901, TemplateID: 1, Count: 1}})
		}},
		{"the buyer confirms first", func(l *logged) { l.saleOpen(); l.feed(botclient.TradePressOtherOk{}) }},
		{"the hide not on offer", func(l *logged) {
			l.feed(botclient.TradeStart{PartnerID: saleBuyer})
			l.feed(botclient.TradeOtherAdd{Item: salePrice(salePays)})
		}},
		{"a fight", func(l *logged) { l.saleOpen(); l.feed(botclient.AutoAttackStart{ObjectID: selfID}) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, _ := saleHolder(t)
			l.requests()
			tt.play(l)
			l.wantsCancel(10 * time.Second)
		})
	}
	t.Run("the buyer out of range", func(t *testing.T) {
		l, _ := saleHolder(t)
		l.requests()
		l.saleOpen()
		l.feed(botclient.TradeOtherAdd{Item: salePrice(salePays)})
		l.want(10*time.Second, "prompt", botwire.ClientAddTradeItem{ObjectID: saleHeld, Count: 1})
		l.feed(botclient.TradeOwnAdd{Item: saleRow}, botclient.TradePressOtherOk{})
		far := saleAt
		far.X += 300
		l.feed(botclient.TeleportToLocation{ObjectID: saleBuyer, Pos: far})
		l.tradeQuiet(30 * time.Second)
		l.feed(botclient.TeleportToLocation{ObjectID: saleBuyer, Pos: saleAt})
		l.want(10*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
	})
}

// Features: trade, market, supplytrip.
//
// A holder's one trade request that ends without a trade is a give-up, told
// by its reason: unanswered after the server's 15 s, refused at once by the
// server's refusal, unsettled when a trade ends not settled; and the holder
// sends no second request.
func TestSpecHandoverSaleFailures(t *testing.T) {
	for _, tt := range []struct {
		name   string
		play   func(l *logged)
		reason string
	}{
		{"unanswered", func(l *logged) { l.framesFor(20 * time.Second) }, "unanswered"},
		{"refused", func(l *logged) { l.feed(botclient.SystemMessage{ID: botclient.MsgTradeDeclined}) }, "refused"},
		{"unsettled", func(l *logged) { l.saleOpen(); l.feed(botclient.SendTradeDone{Success: false}) }, "unsettled"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, _ := saleHolder(t)
			l.requests()
			tt.play(l)
			rec := l.record("errand: gave up")
			if rec["errand"] != "itemsale" || rec["step"] != "request" || rec["reason"] != tt.reason {
				t.Fatalf("give-up record %v, want an item sale's request given up as %s", rec, tt.reason)
			}
			for _, p := range l.framesFor(2 * time.Minute) {
				if _, again := p.(botwire.ClientTradeRequest); again {
					t.Fatal("a second trade request")
				}
			}
		})
	}
}

// Features: trade, workshop, market, store, crafting.
//
// A workshop that took the scroll keeps out of any store until the recipe is
// registered: it learns the scroll (rule recipe), and once the server shows
// the recipe in its book the next session is a workshop's, opened at once
// although a product it carries (the sword) would have the sell store first.
func TestSpecHandoverCrafterRegisters(t *testing.T) {
	l, _ := handoverReady(t, nil, botclient.Item{ObjectID: handProduct, TemplateID: botclient.WorkshopSword, Count: 1})
	l.handoverOpen()
	l.feed(botclient.TradeOtherAdd{Item: handScroll})
	l.want(10*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
	l.feed(botclient.TradePressOwnOk{}, botclient.TradePressOtherOk{})
	l.feed(botclient.SendTradeDone{Success: true}, itemGained(handScrollID, botclient.WorkshopHelmScroll, 1))
	if rule, p := l.next(30 * time.Second); rule != "recipe" || p != botwire.ClientPacket(botwire.ClientUseItem{ObjectID: handScrollID}) {
		t.Fatalf("next frame = rule %q %#v, want the scroll used by rule recipe", rule, p)
	}
	if rule, opened := opensWorkshop(l.raw(5 * time.Minute)); opened {
		t.Fatalf("workshop opened by rule %q with the scroll unregistered", rule)
	}
	l.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: handScrollID, TemplateID: botclient.WorkshopHelmScroll}}}},
		botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{botclient.WorkshopSwordRcp, botclient.WorkshopHelmRcp}})
	if rule, opened := opensWorkshop(l.raw(time.Minute)); !opened || rule != "store" {
		t.Fatalf("workshop opened %v by rule %q once registered, want store", opened, rule)
	}
}

// Features: trade, market, supplytrip.
//
// A holder's post nobody claims is given up when the board drops it (the sale
// roster's window): the holder holds its turn meanwhile, writing no frame and
// no trade request to a buyer that never claimed.
func TestSpecHandoverSaleUnclaimed(t *testing.T) {
	l, _ := salePosted(t)
	for _, p := range l.framesFor(botclient.SaleRosterTTL + time.Minute) {
		if _, beat := p.(botwire.ClientValidatePosition); !beat {
			t.Fatalf("frame %#v while the sale is posted, want the position beat only", p)
		}
	}
	rec := l.record("errand: gave up")
	if rec["errand"] != "itemsale" || rec["step"] != "post" || rec["reason"] != "timeout" {
		t.Fatalf("give-up record %v, want an item sale's post timed out", rec)
	}
}

// Features: trade, market, supplytrip.
//
// A holder that no longer carries the item it posted drops the sale: the
// buyer's claim brings no request.
func TestSpecHandoverSaleItemGone(t *testing.T) {
	l, market := salePosted(t)
	l.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: saleHeld, TemplateID: saleHide}}}})
	l.claimedAt(market, saleAt)
	l.feed(buyerSeen(saleAt))
	for _, p := range l.framesFor(2 * time.Minute) {
		if _, asked := p.(botwire.ClientTradeRequest); asked {
			t.Fatal("a trade request for an item no longer carried")
		}
	}
	if rec := l.record("recipe hand-over over"); rec["why"] != "expired" {
		t.Fatalf("over record %v, want expired", rec)
	}
}

// Features: trade, market, supplytrip.
//
// A claimed sale whose buyer is not in sight holds the holder's turn; the
// request goes out once the buyer shows.
func TestSpecHandoverSaleBuyerOutOfSight(t *testing.T) {
	l, market := salePosted(t)
	l.claimedAt(market, saleAt)
	l.tradeQuiet(time.Minute)
	l.feed(buyerSeen(saleAt))
	l.requests()
}

// Features: trade, market, supplytrip.
//
// A holder whose buyer stands ready farther than the trade's reach (100 units)
// in the same town walks to where it stands (rule handover), the buyer out of
// sight first and then in sight, and sends the one trade request only once the
// walk is over.
func TestSpecHandoverSaleWalks(t *testing.T) {
	l, market := salePosted(t)
	far := botclient.Point{X: saleAt.X + 400}
	l.claimedAt(market, far)
	rule, p := l.next(time.Minute)
	mv, ok := p.(botwire.ClientMoveBackwardToLocation)
	if !ok || rule != handRule {
		t.Fatalf("first frame = rule %q %#v, want a walk by rule %q to the buyer's place", rule, p, handRule)
	}
	l.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(mv.Origin), Dest: botclient.Point(mv.To)})
	l.feed(buyerSeen(far))
	l.tradeQuiet(2 * time.Second) // 300 units off at its run speed: the walk is not over
	l.requests()
}
