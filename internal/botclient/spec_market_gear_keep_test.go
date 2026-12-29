package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

func init() { registerSpecs(TestSpecMarketGearKeptFallback) }

// Features: market, gear, supplytrip, trade.
//
// A fighter wearing a shadow sword carries the permanent sword it bought for the
// rental's expiry, the one the gear rule keeps and does not put on. A customer of
// the board asks for that sword, at more than for anything else: the bot posts no
// sale of it, only of the material another customer asks for (#1677). The present
// brain posts the sword.
func TestSpecMarketGearKeptFallback(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the keep of what gear keeps from a customer sale is the new brain's only")
	}
	const (
		customer int32 = 0x10000009
		worn     int32 = 601
		kept     int32 = 602
		price    int32 = 100_000
	)
	board := botclient.NewStoreRegistry([]botclient.Point{saleAt}, nil, 5, 150)
	piece := func(item int32, pays int64) botclient.DemandPiece {
		var p botclient.DemandPiece
		p.SetItem(item)
		p.SetMost(pays)
		p.SetPays(pays)
		p.SetUnits(1)
		return p
	}
	board.SetDemand(customer, []botclient.DemandPiece{piece(botclient.ShadowCSword, int64(price)), piece(saleHide, int64(salePays))})
	cfg := supplyConfig(t)
	cfg.Market = board
	botclient.AddShops(cfg.Travel, nil, grocerBuyList)
	botclient.AddShadowGear(cfg.Travel)
	botclient.SetPrice(cfg.Travel, saleHide, 100)
	botclient.SetPrice(cfg.Travel, botclient.ShadowCSword, 1000)
	l := newLogged(t, cfg)
	shadow := botclient.ShadowWorn(1000)
	shadow.ObjectID = worn
	sword := botclient.Item{ObjectID: kept, TemplateID: botclient.ShadowCSword, Count: 1, BodySlot: shadow.BodySlot}
	carried := []botclient.Event{
		msExpertise(2),
		botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: shadow}, {State: botclient.ItemAdded, Item: sword}}},
	}
	// As much junk as a merchant visit is due for (ShopPolicy.SellAt).
	for _, it := range junk(cfg.Persona.Shop.SellAt) {
		carried = append(carried, itemGained(it.ObjectID, it.TemplateID, it.Count))
	}
	l.runsOutOfPotions(carried...)
	l.feed(itemGained(saleHeld, saleHide, 1))
	l.asksGatekeeperList()
	l.asksGatekeeperTown()
	l.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: saleAt})
	l.framesFor(time.Minute)
	posted := l.records("demand: item sale posted")
	if len(posted) == 0 {
		t.Fatal("no sale posted, want the material's")
	}
	for _, rec := range posted {
		if rec["item"] != float64(saleHide) || rec["price"] != float64(salePays) {
			t.Fatalf("posted record %v, want the material's sale alone", rec)
		}
	}
}
