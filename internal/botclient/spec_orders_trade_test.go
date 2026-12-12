package botclient_test

// The orders around a trade's end (docs/brain-orders.md): the world clears
// the trade with SendTradeDone, so what a hand-over learns from it is read
// before.

import (
	"bytes"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// tradesWith plays s on to its trade request to partner, opens the trade and
// settles it.
func (s *logged) tradesWith(partner int32) {
	s.t.Helper()
	deadline := s.now.Add(30 * time.Second)
	for {
		if _, p := s.next(deadline.Sub(s.now)); p == botwire.ClientPacket(botwire.ClientTradeRequest{ObjectID: partner}) {
			break
		}
	}
	s.feed(botclient.TradeStart{PartnerID: partner})
	s.feed(botclient.SendTradeDone{Success: true})
}

// Features: party fare, trade.
//
// The giver's fare is paid when the trade with its receiver settles: the
// partner of the trade the settlement clears.
func TestSpecOrderFareBeforeApply(t *testing.T) {
	claims := botclient.NewPartyClaims()
	cfg := specConfig()
	claims.Apply(&cfg)
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{Maker: hereSpot, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 3}}, 1)
	cfg.Nav = botclient.FixtureNav(t)
	l := newLogged(t, cfg)
	l.enter(me(0, 20, 0), leader, itemGained(0x30000009, 57, 9000))
	l.slot(botclient.CommandJoin, leaderName)
	l.feed(botclient.AskJoinParty{Requester: leaderName})
	l.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	l.feed(joinedBy)
	claims.CallFare(leaderName, leaderID, leaderName, 800, 1000)
	l.tradesWith(leaderID)
	l.record("party fare: handed")
}

// Features: crafting hand-over, trade.
//
// The hand-over to a receiver is over when the trade with it settles: the
// partner of the trade the settlement clears.
func TestSpecOrderCraftGiveBeforeApply(t *testing.T) {
	const hide int32 = 1864
	ground := botclient.NewGroundClaims()
	cfg := specConfig()
	cfg.Ground = ground
	l := newLogged(t, cfg)
	l.enter(me(0, 20, 0), leader)
	l.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Loot: botclient.LootFindersKeepers, Members: []botclient.PartyMember{leaderRow}})
	ground.KeepOrder(leaderID, []int32{hide}, l.now)
	l.framesFor(3 * time.Second)
	l.feed(itemGained(0x30000009, hide, 3))
	l.feed(botclient.PartySmallWindowDeleteAll{})
	l.tradesWith(leaderID)
	if why := l.record("party loot: crafting hand-over over")["why"]; why != "handed" {
		t.Fatalf("hand-over over: %v, want handed", why)
	}
}

// Features: valuables round, trade.
//
// A sale of a valuable is counted from the trade, which the trade's end
// clears.
func TestSpecOrderValuableSaleBeforeApply(t *testing.T) {
	const keeper, buyer, sword int32 = 0x20000021, 0x10000007, 0x30000021
	reg := botmetrics.NewRegistry()
	cfg := specConfig()
	cfg.Persona.Valuables = botclient.DefaultValuablePolicy()
	cfg.Nav, cfg.Travel = botclient.FixtureNav(t), botclient.FixtureRound()
	cfg.Stores = botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150)
	cfg.Ads = botclient.NewAdBoard(botclient.DefaultAdRegionGap, botclient.DefaultAdProcessPerHour)
	cfg.Metrics = reg.NewBot()
	held := botclient.Item{ObjectID: sword, TemplateID: botclient.ValuableSword, Count: 1, BodySlot: botclient.RightHandSlot}
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0),
		botclient.NPCInfo{ObjectID: keeper, NPCID: botclient.KeeperNPC, Pos: botclient.Point{X: 300}},
		botclient.ItemList{Items: []botclient.Item{held}})

	// The look at the private warehouse, after which a round opens.
	s.until("select", botwire.ClientAction{})
	s.feed(botclient.MyTargetSelected{ObjectID: keeper})
	s.until("talk", botwire.ClientAction{})
	s.feed(botclient.KeeperPage(keeper))
	s.until("open", botwire.ClientRequestBypassToServer{})
	s.feed(botclient.WarehouseWithdrawList{Type: 1})
	for {
		if _, p := s.next(10 * time.Minute); reflect.TypeOf(p) == reflect.TypeOf(botwire.ClientSay2{}) {
			break
		}
	}

	row := botclient.TradeItem{ObjectID: sword, TemplateID: botclient.ValuableSword, Count: 1}
	s.feed(botclient.CharInfo{ObjectID: buyer, Name: "buyer", Pos: botclient.Point{Y: 100}, RunSpeed: 100, Running: true})
	s.feed(botclient.TradeStart{PartnerID: buyer, Items: []botclient.TradeItem{row}})
	s.until("offer", botwire.ClientAddTradeItem{})
	s.feed(botclient.TradeOwnAdd{Item: row}, botclient.TradeOtherAdd{Item: botclient.TradeItem{ObjectID: 900, TemplateID: 57, Count: 10_000_000}})
	s.until("confirm", botwire.ClientTradeDone{})
	s.feed(botclient.TradePressOwnOk{}, botclient.TradePressOtherOk{}, botclient.SendTradeDone{Success: true})
	if got := reg.Collect(s.now).ValuablesSold[botmetrics.ViaTrade]; got != 1 {
		t.Fatalf("%d valuables sold by trade, want 1", got)
	}
}

// Features: customer sale, trade.
//
// A sale hands over in the trade with the buyer that claimed it, told by the
// open trade's partner, which the trade's end clears.
func TestSpecOrderHandoverBeforeApply(t *testing.T) {
	const buyer, hide, held int32 = 0x10000007, 1864, 0x30000031
	var log bytes.Buffer
	market := botclient.NewStoreRegistry([]botclient.Point{{X: botclient.TravelDest}}, nil, 5, 150)
	market.DemandPays(buyer, hide, 1000)
	cfg := supplyConfig(t)
	cfg.Market = market
	s := newSpecOf(t, cfg, botclient.LoggingBrain(slog.New(slog.NewTextHandler(&log, nil))))
	s.arrivesByGatekeeper(itemGained(held, hide, 1))

	at := botclient.Point{X: botclient.TravelDest}
	s.framesFor(20 * time.Second) // lands and posts its sale
	if !market.StandReady(selfID, buyer, at, s.now) {
		t.Fatalf("no sale posted: %s", log.String())
	}
	s.feed(botclient.CharInfo{ObjectID: buyer, Name: "buyer", Pos: at, RunSpeed: 100, Running: true})
	s.until("trade request", botwire.ClientTradeRequest{})
	s.feed(botclient.TradeStart{PartnerID: buyer})
	s.feed(botclient.SendTradeDone{Success: true})
	if !strings.Contains(log.String(), "demand: item sold") {
		t.Fatalf("the sale is not handed over: %s", log.String())
	}
}
