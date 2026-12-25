package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The scroll of a hand-over reaches the crafter's bag one InventoryUpdate after the trade's end
// (the server batches an inventory's changes on a 333 ms tick, #1570): the specs here play the
// bot through that gap. The cast is the registers spec's (spec_handover_test.go).

// handHeldID is the object of a scroll of the helm's recipe the workshop carried before the trade.
const handHeldID int32 = 0x30000f03

// handTraded plays a crafter (carrying items) through a hand-over trade to the server's
// SendTradeDone, the scroll not in its bag yet.
func handTraded(t *testing.T, items ...botclient.Item) *logged {
	t.Helper()
	l, _ := handoverReady(t, nil, append(items, botclient.Item{ObjectID: handProduct, TemplateID: botclient.WorkshopSword, Count: 1})...)
	l.handoverOpen()
	l.feed(botclient.TradeOtherAdd{Item: handScroll})
	l.want(10*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
	l.feed(botclient.TradePressOwnOk{}, botclient.TradePressOtherOk{})
	l.feed(botclient.SendTradeDone{Success: true})
	return l
}

// Features: trade, workshop, market, store, crafting.
//
// A workshop whose trade ended before the scroll reached its bag keeps out of any store while it
// waits for the scroll: it opens nothing in the gap, and the scroll's arrival has it learned
// (rule recipe) as in the registers spec, not a workshop opened over the recipe's use.
func TestSpecHandoverScrollAfterTrade(t *testing.T) {
	l := handTraded(t)
	if rule, opened := opensWorkshop(l.raw(time.Second)); opened {
		t.Fatalf("workshop opened by rule %q before the scroll reached the bag", rule)
	}
	l.feed(itemGained(handScrollID, botclient.WorkshopHelmScroll, 1))
	if rule, p := l.next(30 * time.Second); rule != "recipe" || p != botwire.ClientPacket(botwire.ClientUseItem{ObjectID: handScrollID}) {
		t.Fatalf("next frame = rule %q %#v, want the scroll used by rule recipe", rule, p)
	}
}

// Features: trade, workshop, market, store, crafting.
//
// A workshop whose scroll never reaches its bag stops waiting for it at the bound
// (HandoverScrollWait): it opens nothing before, and its next session is a workshop one after.
func TestSpecHandoverScrollNeverComes(t *testing.T) {
	l := handTraded(t)
	if rule, opened := opensWorkshop(l.raw(botclient.HandoverScrollWait - time.Second/2)); opened {
		t.Fatalf("workshop opened by rule %q before the bound", rule)
	}
	if rule, opened := opensWorkshop(l.raw(botclient.HandoverScrollWait + time.Minute)); !opened || rule != "store" {
		t.Fatalf("workshop opened %v by rule %q past the bound, want store", opened, rule)
	}
}

// Features: trade, workshop, market, store, crafting.
//
// A workshop that already carried a scroll of the recipe before the trade waits for the traded
// one all the same: the bag's one scroll is not the arrival, and the scroll's use that takes the
// bag back to what it held before ends the wait at once, although a scroll is left in it.
func TestSpecHandoverScrollPreHeld(t *testing.T) {
	l := handTraded(t, botclient.Item{ObjectID: handHeldID, TemplateID: botclient.WorkshopHelmScroll, Count: 1})
	if rule, opened := opensWorkshop(l.raw(time.Second)); opened {
		t.Fatalf("workshop opened by rule %q before the traded scroll reached the bag", rule)
	}
	l.feed(itemGained(handScrollID, botclient.WorkshopHelmScroll, 1))
	l.raw(time.Second)
	l.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: handScrollID, TemplateID: botclient.WorkshopHelmScroll}}}})
	if rule, opened := opensWorkshop(l.raw(10 * time.Second)); !opened || rule != "store" {
		t.Fatalf("workshop opened %v by rule %q once the traded scroll was used, want store", opened, rule)
	}
}

func init() {
	registerSpecs(
		TestSpecHandoverScrollAfterTrade,
		TestSpecHandoverScrollNeverComes,
		TestSpecHandoverScrollPreHeld,
	)
}
