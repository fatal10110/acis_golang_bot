package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of a town visit's several customer sales (#1667, #1669, docs/new-brain/market.md "A town
// visit's sales"), on the new brain: the present brain posts one a visit, and a spec says so where
// the brains differ (onNewBrain).
func init() {
	registerSpecs(TestSpecSaleRoundsSold, TestSpecSaleRoundsExpired, TestSpecSaleRoundsFailed, TestSpecSaleRoundsUnwanted)
}

// saleRoundsGear is a piece a customer demands at far more over a merchant than the hide.
const (
	saleRoundsGear     int32 = 5001
	saleRoundsCustomer int32 = 0x10000009
)

// saleRoundsBot is a bot that landed in a board town holding items, where the scripted buyer's
// workshop wants the hide at salePays: its visit's first sale is posted.
func saleRoundsBot(t *testing.T, edit func(*botclient.StoreRegistry), items ...botclient.Event) (*logged, *botclient.StoreRegistry) {
	t.Helper()
	market := botclient.NewStoreRegistry([]botclient.Point{saleAt}, nil, 5, 150)
	botclient.BoardPublish(t, market, saleAt, botclient.ProjectBoardWorkshop(saleBuyer, 1), specStart)
	botclient.BoardWant(market, saleBuyer, saleHide, 1, int64(salePays), specStart)
	if edit != nil {
		edit(market)
	}
	cfg := supplyConfig(t)
	cfg.Market = market
	l := newLogged(t, cfg)
	l.arrivesByGatekeeper(items...)
	l.framesFor(20 * time.Second) // lands and posts its sale
	return l, market
}

// salesPosted are the items of the sale posts the log records, in order.
func salesPosted(l *logged) []int32 {
	var out []int32
	for _, r := range l.records("demand: item sale posted") {
		out = append(out, int32(r["item"].(float64)))
	}
	return out
}

// Features: trade, market, supplytrip.
//
// A sold unit is followed in the same visit by the next of the hides the workshop wants, a new
// entry beside the done one (#1669); the present brain posts no second sale.
func TestSpecSaleRoundsSold(t *testing.T) {
	l, market := saleRoundsBot(t, nil, itemGained(saleHeld, saleHide, 3))
	l.claimedAt(market, saleAt)
	l.feed(buyerSeen(saleAt))
	l.requests()
	l.saleOpen()
	l.feed(botclient.TradeOtherAdd{Item: salePrice(salePays)})
	l.want(10*time.Second, "prompt", botwire.ClientAddTradeItem{ObjectID: saleHeld, Count: 1})
	l.feed(botclient.TradeOwnAdd{Item: saleRow}, botclient.TradePressOtherOk{})
	l.want(10*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
	l.feed(botclient.TradePressOwnOk{}, botclient.SendTradeDone{Success: true})
	l.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: botclient.Item{ObjectID: saleHeld, TemplateID: saleHide, Count: 2}}}})
	l.framesFor(time.Minute)
	got := salesPosted(l)
	if !onNewBrain(t) {
		if !slices.Equal(got, []int32{saleHide}) {
			t.Fatalf("posts %v, want the present brain's one", got)
		}
		return
	}
	if want := []int32{saleHide, saleHide}; !slices.Equal(got, want) {
		t.Fatalf("posts %v, want %v", got, want)
	}
	if st := market.HandoverStates(l.now); !slices.Equal(st, []string{"done", "posted"}) {
		t.Fatalf("board %v, want the sold entry and the next post", st)
	}
}

// Features: market, supplytrip, trade.
//
// A customer's piece goes first, the most over a merchant, but gives way after HandoverPostTTL to
// the hide the workshop wants; the present brain posts one of them.
func TestSpecSaleRoundsExpired(t *testing.T) {
	l, market := saleRoundsBot(t, func(m *botclient.StoreRegistry) { m.DemandPays(saleRoundsCustomer, saleRoundsGear, 100000) },
		itemGained(saleHeld, saleHide, 1), itemGained(0x30000032, saleRoundsGear, 1))
	l.framesFor(botclient.HandoverPostTTL)
	got := salesPosted(l)
	if !onNewBrain(t) {
		if len(got) != 1 {
			t.Fatalf("posts %v, want the present brain's one", got)
		}
		return
	}
	if want := []int32{saleRoundsGear, saleHide}; !slices.Equal(got, want) {
		t.Fatalf("posts %v, want %v", got, want)
	}
	if st := market.HandoverStates(l.now); !slices.Equal(st, []string{"posted"}) {
		t.Fatalf("board %v, want the second post alone", st)
	}
}

// Features: trade, market, supplytrip.
//
// A sale whose trade request the claimer refused ends the visit's sales: the bot posts no other,
// though the workshop still wants the hides it carries.
func TestSpecSaleRoundsFailed(t *testing.T) {
	l, market := saleRoundsBot(t, nil, itemGained(saleHeld, saleHide, 3))
	l.claimedAt(market, saleAt)
	l.feed(buyerSeen(saleAt))
	l.requests()
	l.feed(botclient.SystemMessage{ID: botclient.MsgTradeDeclined})
	l.framesFor(time.Minute)
	if got := salesPosted(l); !slices.Equal(got, []int32{saleHide}) {
		t.Fatalf("posts %v, want the one", got)
	}
}

// Features: market, supplytrip, trade.
//
// A sale whose workshop wants the hide no longer is taken off the board before its window ends;
// the present brain leaves its post there.
func TestSpecSaleRoundsUnwanted(t *testing.T) {
	l, market := saleRoundsBot(t, nil, itemGained(saleHeld, saleHide, 3))
	botclient.BoardWant(market, saleBuyer, saleHide, 0, 0, l.now)
	l.framesFor(10 * time.Second)
	want := []string{}
	if !onNewBrain(t) {
		want = []string{"posted"}
	}
	if st := market.HandoverStates(l.now); !slices.Equal(st, want) {
		t.Fatalf("board %v, want %v", st, want)
	}
}
