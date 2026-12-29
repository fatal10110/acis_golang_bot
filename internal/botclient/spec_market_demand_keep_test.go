package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

func init() { registerSpecs(TestSpecMarketDemandKeepWanted) }

// Features: market, shop, supplytrip, trade.
//
// A find of a material only the board's wants name, one the ledger does not (a
// workshop that can craft it takes it off the ledger, #1657), is not junk: the
// bot sells a merchant the rest of its junk and keeps it, and posts its sale at
// the want's price once the workshop is in its town. The present brain keeps by
// the ledger alone.
func TestSpecMarketDemandKeepWanted(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the keep of a material only the wants name is the new brain's only")
	}
	const workshop int32 = 0x10000009
	board := botclient.NewStoreRegistry([]botclient.Point{saleAt}, nil, 5, 150)
	var want botclient.WantPiece
	want.SetItem(saleHide)
	want.SetUnits(1)
	want.SetPrice(int64(salePays))
	board.SetWants(workshop, []botclient.WantPiece{want})
	cfg := supplyConfig(t)
	cfg.Market = board
	// No merchant spawn: the bot knows the merchant once it sees it, in town.
	botclient.AddShops(cfg.Travel, nil, grocerBuyList)
	botclient.SetPrice(cfg.Travel, saleHide, 100)
	l := newLogged(t, cfg)
	// As much other junk as a merchant visit is due for (ShopPolicy.SellAt).
	stacks := junk(cfg.Persona.Shop.SellAt)
	var carried []botclient.Event
	for _, it := range stacks {
		carried = append(carried, itemGained(it.ObjectID, it.TemplateID, it.Count))
	}
	l.runsOutOfPotions(carried...)
	l.feed(itemGained(saleHeld, saleHide, 1))
	l.asksGatekeeperList()
	l.asksGatekeeperTown()
	l.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: saleAt})
	if found := l.record("hunt: demand found"); found["item"] != float64(saleHide) {
		t.Fatalf("found record %v, want the wanted material", found)
	}
	if got := board.Ledger().HuntWorth(saleHide); got != 0 {
		t.Fatalf("the ledger names the material at %d, want the wants alone", got)
	}
	l.feed(botclient.NPCInfo{ObjectID: grocerID, NPCID: grocerNPC, Pos: saleAt})
	p := l.shops(time.Minute)
	if click, ok := p.(botwire.ClientAction); !ok || click.ObjectID != grocerID {
		t.Fatalf("first frame of the shop in town = %#v, want a click on the merchant", p)
	}
	l.feed(botclient.MyTargetSelected{ObjectID: grocerID})
	p = l.shops(10 * time.Second)
	if click, ok := p.(botwire.ClientAction); !ok || click.ObjectID != grocerID {
		t.Fatalf("second frame of the shop in town = %#v, want a talk to the merchant", p)
	}
	l.feed(merchantPage(grocerID, grocerList))
	l.wantShop(5*time.Second, botwire.ClientRequestBypassToServer{Command: sellLink(grocerID)})
	l.feed(sellWindow(append(stacks, stack(saleHeld, saleHide, 1))...))
	l.wantShop(5*time.Second, sale(stacks...))
	// The workshop opens in the town: the material's sale is posted.
	botclient.BoardRosterIn(board, 0, workshop, 5)
	var sold botclient.InventoryUpdate
	for _, it := range stacks {
		sold.Changes = append(sold.Changes, botclient.ItemChange{State: botclient.ItemRemoved, Item: it})
	}
	l.feed(sold)
	l.framesFor(20 * time.Second)
	rec := l.record("demand: item sale posted")
	if rec["item"] != float64(saleHide) || rec["price"] != float64(salePays) || rec["town"] != float64(0) {
		t.Fatalf("posted record %v, want the material at the want's price in the workshop's town", rec)
	}
	if st := board.HandoverStates(l.now); len(st) != 1 || st[0] != "posted" {
		t.Fatalf("board %v, want the sale posted", st)
	}
}
