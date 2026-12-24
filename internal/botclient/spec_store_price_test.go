package botclient_test

// The private store's price of a template it forgot after a sale (#1488): the unit price the store
// keeps for a loot template lives with the template, so one the bot sold out of an open store and
// carries no more is forgotten whole, price included, as the unsold run is.

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Features: store.
//
// A template that sold out of an open store while its unsold sibling kept the store open to its
// deadline is forgotten at that deadline with its lowered price: loot of it that comes later is
// another object and lists at the session's markup (140 %: 700), not at the price the template
// carried when it sold (126 %: 630).
//
// Three sessions of the skin and the sword at 140 %: both unsold (the sword is lowered to 126 %),
// the sword listed at 630 and sold out while the skin stays unsold (117 %), then a new sword
// listed at 700 beside the skin at 5.
func TestSpecStoreForgetsASoldTemplatesPrice(t *testing.T) {
	s := storeSelling(t)
	if !s.storeRun(storeCandidates(storeGoods()...), storeBoth(), nil) {
		t.Fatal("no second session")
	}
	soldSword := func(s *spec) { s.feed(storeRemoved(107, stoneSwordID)) }
	if !s.storeRun(storeCandidates(storeGoods()...), storeRows126, soldSword) {
		t.Fatal("no third session")
	}
	sword2 := botclient.Item{ObjectID: 120, TemplateID: stoneSwordID, Count: 1, BodySlot: 128}
	s.feed(itemGained(sword2.ObjectID, sword2.TemplateID, 1))
	rows := []botwire.StoreRow{{Object: 102, Count: 10, Price: 5}, {Object: 120, Count: 1, Price: 700}}
	if !s.storeRun(storeCandidates(storeGoods()[0], sword2), rows, nil) {
		t.Fatal("no fourth session")
	}
}
