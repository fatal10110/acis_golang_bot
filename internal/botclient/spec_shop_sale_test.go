package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Features: shop.
//
// A sale is answered by its rows leaving the inventory, whether or not adena
// moved: the visit goes on to the purchase at once. A change that takes none
// of them leaves the sale unanswered, and the errand gives the sale up.
func TestSpecShopSaleAnswer(t *testing.T) {
	stacks := junk(2)
	removed := func(items ...botclient.Item) botclient.InventoryUpdate {
		var u botclient.InventoryUpdate
		for _, it := range items {
			u.Changes = append(u.Changes, botclient.ItemChange{State: botclient.ItemRemoved, Item: it})
		}
		return u
	}
	modified := func(it botclient.Item) botclient.InventoryUpdate {
		return botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: it}}}
	}
	tests := []struct {
		name   string
		answer botclient.Event
		taken  bool
	}{
		{name: "sold for nothing: the rows leave, no adena moves", answer: removed(stacks...), taken: true},
		{name: "one row taken, the other skipped", answer: removed(stacks[1]), taken: true},
		{name: "a full item list without the rows", answer: carrying(adena(5000), potions(2), spirits(100)), taken: true},
		{name: "another item changes", answer: modified(potions(1))},
		{name: "adena alone changes", answer: modified(adena(5050))},
		{name: "a full item list with the rows", answer: carrying(append([]botclient.Item{adena(5000), potions(2), spirits(100)}, stacks...)...)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: botclient.GiveUpNames()})
			cfg := shopRowConfig(t)
			cfg.Metrics = reg.NewBot()
			s := newSpec(t, cfg)
			s.meetsMerchant(leader, carrying(append([]botclient.Item{adena(5000), potions(2), spirits(100)}, stacks...)...))
			s.asksSellWindow()
			s.feed(sellWindow(stacks...))
			s.wantShop(5*time.Second, sale(stacks...))
			sent := s.now
			// The sold page comes first: the server sends the inventory
			// changes on its next tick.
			s.feed(botclient.NpcHtmlMessage{ObjectID: grocerID, HTML: `<html><body>Thank you.</body></html>`}, tc.answer)
			// The sold page has no links: the visit goes on with a talk.
			p := s.shops(botclient.ShopReplyTimeout + 5*time.Second)
			if click, ok := p.(botwire.ClientAction); !ok || click.ObjectID != grocerID {
				t.Fatalf("next frame of the shop = %#v, want a talk to the grocer", p)
			}
			if waited := s.now.Sub(sent); (waited < botclient.ShopReplyTimeout) != tc.taken {
				t.Fatalf("talked again %s after the sale, reply timeout %s, sale taken %t", waited, botclient.ShopReplyTimeout, tc.taken)
			}
			gaveUp := uint64(0)
			if !tc.taken {
				gaveUp = 1
			}
			if got := reg.Collect(s.now).ErrandGiveUps["shop/request/unanswered"]; got != gaveUp {
				t.Fatalf("unanswered sales given up = %d, want %d", got, gaveUp)
			}
			s.feed(merchantPage(grocerID, grocerList))
			s.wantShop(5*time.Second, botwire.ClientRequestBypassToServer{Command: buyLink(grocerID, grocerList)})
		})
	}
}
