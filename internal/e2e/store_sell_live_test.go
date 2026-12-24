package e2e

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The buy store a second client opens for TestLiveBuyStoreSale: Animal
// Skin (reference price 150, so a merchant pays 75) wanted at 105, 70 %
// of its reference price, more than the bot carries.
const (
	sellSkin       int32 = 1867
	sellSkins      int32 = 10
	sellSkinPrice  int32 = 105
	sellSkinWanted int32 = 20
	sellOwnerAdena int32 = 10000
)

// TestLiveBuyStoreSale has a second client open a private buy store on
// open ground, out of sight of any merchant, wanting Animal Skins over the
// merchant's buy-back (docs/crafter-market.md section 7.2, #792). A bot
// carrying skins as junk logs in next to it: it peeks at the store, and
// answers the PrivateStoreListBuy with one RequestPrivateStoreSell that
// sells every skin at the listed price.
func TestLiveBuyStoreSale(t *testing.T) {
	t.Parallel()
	liveBuyStoreSale(t, armPresent)
}

// TestLiveBuyStoreSaleNewBrain is TestLiveBuyStoreSale with the seller on the new brain (part of
// #1164).
func TestLiveBuyStoreSaleNewBrain(t *testing.T) {
	t.Parallel()
	liveBuyStoreSale(t, armStoreNewBrain)
}

// liveBuyStoreSale is the scenario of TestLiveBuyStoreSale for a seller of arm, accounts of the
// group beside the arm's suffix; the arms' stores open on openGround one at a time (openGroundStore).
func liveBuyStoreSale(t *testing.T, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &openGroundStore)
	ctx := scenarioCtx(t, 12*time.Minute)
	travel, items := townData(t, tg)
	gm := enterGM(t, ctx, tg)
	sellerAcc, _ := tg.Account("bss"+arm.suffix, 1)
	ownerAcc, _ := tg.Account("bss"+arm.suffix, 2)
	strip(t, ctx, tg, gm, with(items, consumables...), sellerAcc, &botclient.HumanFighter,
		stripEnd{at: openGround, adena: 100, carry: map[int32]int32{sellSkin: sellSkins}}, squiresSword, squiresShirt, squiresPants)

	owner := enter(t, ctx, tg, ownerAcc, character(t, ownerAcc, nil), nil)
	recallClient(t, ctx, gm, owner)
	// The manage window offers only templates the owner holds.
	giveClient(t, ctx, gm, owner, sellSkin, 1)
	giveClient(t, ctx, gm, owner, adena, sellOwnerAdena)
	openBuyStore(t, ctx, gm, owner, sellSkin, sellSkinWanted, sellSkinPrice)
	t.Logf("%s buys %d skins at %d", owner.Self.Name, sellSkinWanted, sellSkinPrice)

	seller := runTownBotOn(t, ctx, tg, sellerAcc, arm, &botclient.HumanFighter, travel, func(p *botclient.Persona) {
		// No merchant visit: a merchant in sight only, and none is.
		p.Shop.Reach = 0
		p.Gear.Buy = false
	})
	from := seller.seen()
	untilServed(t, ctx, seller.name+" sells the skins", seller.watch, storeSellRefused(seller.watch, owner.Self.ObjectID), func() string {
		switch {
		case len(sentOf(seller.watch.Sent(), botclient.OpRequestPrivateStoreSell)) == 0:
			return fmt.Sprintf("no RequestPrivateStoreSell (rule %q)", seller.bot.Status().Rule)
		case seller.carries(sellSkin) != 0:
			return fmt.Sprintf("skins %v", seller.counts(sellSkin, from))
		}
		return ""
	})
	sales := sentOf(seller.watch.Sent(), botclient.OpRequestPrivateStoreSell)
	if len(sales) != 1 {
		t.Errorf("%s sent %d RequestPrivateStoreSell, want one for the one list", seller.name, len(sales))
	}
	for _, p := range sales {
		if p.Target != owner.Self.ObjectID {
			t.Errorf("%s sold to %d, want %s's store %d", seller.name, p.Target, owner.Self.Name, owner.Self.ObjectID)
		}
	}
	got := seller.counts(adena, from)
	// The counts start at 0 when from comes before the ItemList: the
	// least it held after it is what it had before it was paid.
	held := slices.DeleteFunc(slices.Clone(got), func(n int32) bool { return n == 0 })
	if earned := held[len(held)-1] - slices.Min(held); earned != sellSkins*sellSkinPrice {
		t.Errorf("%s earned %d adena (%v), want %d", seller.name, earned, got, sellSkins*sellSkinPrice)
	}
	t.Logf("%s sold skins %v for adena %v", seller.name, seller.counts(sellSkin, from), got)
}

// storeSellRefused fails a sale to store's buy store the server answered
// with a refusal: the owner short of adena, weight or slots, or the seller
// not allowed to trade. Any other refusal is silent.
func storeSellRefused(w *Watch, store int32) RefusalCheck {
	return RefusalCheck{
		From:     len(w.Sent()),
		Packet:   func(s Sent) bool { return s.Op == botclient.OpRequestPrivateStoreSell && s.Target == store },
		Messages: []int32{msgNotAuthorized, msgNotEnoughAdena, msgWeightLimitExceeded, msgSlotsFull},
	}
}

// openBuyStore opens c's private buy store wanting count of template tmpl
// at price, as a player does: the manage window first, then the title and
// the list. It waits until the GM, next to c, sees the store open.
func openBuyStore(t *testing.T, ctx context.Context, gm *GMClient, c *Client, tmpl, count, price int32) {
	t.Helper()
	if err := c.Send(ctx, botwire.EncodeRequestPrivateStoreManageBuy()); err != nil {
		t.Fatal(err)
	}
	ev, err := c.Await(ctx, 30*time.Second, func(ev botclient.Event) bool {
		_, ok := ev.(botclient.PrivateStoreManageListBuy)
		return ok
	})
	if err != nil {
		t.Fatalf("%s's buy store manage window: %v", c.Self.Name, err)
	}
	if !slices.ContainsFunc(ev.(botclient.PrivateStoreManageListBuy).Candidates, func(it botclient.BuyStoreItem) bool { return it.TemplateID == tmpl }) {
		t.Fatalf("%s's buy store manage window offers no %d", c.Self.Name, tmpl)
	}
	if err := c.Send(ctx, botwire.EncodeSetPrivateStoreMsgBuy("e2e")); err != nil {
		t.Fatal(err)
	}
	if err := c.Send(ctx, botwire.EncodeSetPrivateStoreListBuy([]botwire.BuyListRow{{TemplateID: tmpl, Count: count, Price: price}})); err != nil {
		t.Fatal(err)
	}
	if _, err := gm.Await(ctx, 30*time.Second, func(ev botclient.Event) bool {
		switch e := ev.(type) {
		case botclient.CharInfo:
			return e.ObjectID == c.Self.ObjectID && e.StoreType == 3
		case botclient.PrivateStoreMsgBuy:
			return e.OwnerID == c.Self.ObjectID
		}
		return false
	}); err != nil {
		t.Fatalf("the GM sees %s's buy store open: %v", c.Self.Name, err)
	}
}
