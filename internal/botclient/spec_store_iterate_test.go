package botclient_test

// The private store's specs of the unsold loot (docs/plan.md "merchant
// (PR4)", #945): a store that reached its deadline lists what sold none at a
// markup lowered by a third of the way to 100 %, the next opening waits for
// the bot to leave every store town and come back, and a template unsold
// three sessions in a row is no longer store loot.
//
// The markup is fixed at 140 %: the unsold rows list at 126 and 117 %,
// whose prices (half the reference price, times the markup) the tables below
// spell out.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The rows of a store of the skin and the sword at the markups of the unsold
// run after the first, 140: 126 and 117 percent.
var (
	storeRows126 = []botwire.StoreRow{{Object: 102, Count: 10, Price: 6}, {Object: 107, Count: 1, Price: 630}}
	storeRows117 = []botwire.StoreRow{{Object: 102, Count: 10, Price: 5}, {Object: 107, Count: 1, Price: 585}}
)

// storeFar is a place out of every store town of the specs' registry.
var storeFar = botclient.Point{X: 5 * botclient.StoreTownRadius}

// storeRun plays one session of an opening that asked for its manage window:
// the list of rows from candidates, the store shown open, during (nil for
// nothing) at the open store, then the deadline's quit and stand-up, and the
// bot out of town and back. It reports whether the bot asks for the manage
// window of another session within the Retry and a minute.
func (s *spec) storeRun(candidates []botclient.StoreItem, rows []botwire.StoreRow, during func(*spec)) bool {
	s.t.Helper()
	s.storeListed(candidates, storeList(rows...))
	s.storeShown(1)
	if during != nil {
		during(s)
	}
	s.storeQuitsAndStands(storeSession + time.Minute)
	s.feed(storeAt(storeFar))
	s.raw(time.Minute)
	s.feed(storeAt(botclient.Point{}))
	_, ok := s.storePlayTo(storeRetry+time.Minute, storeManage)
	return ok
}

// storeSelling is a merchant of sessions of storeSession carrying storeCarried.
func storeSelling(t *testing.T) *spec {
	t.Helper()
	return storeAsks(t, storeDeadlineConfig(storeSession), storeCarried()...)
}

// storeRemoved is the bot's object gone from its inventory.
func storeRemoved(object, template int32) botclient.InventoryUpdate {
	return botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: object, TemplateID: template}},
	}}
}

// Features: store.
//
// A store that reached its deadline with a row unsold lists it again at a
// markup a third of the way lower to the NPC buy-back price, session after
// session, and gives it up to the NPC shop after the third (it opens no store
// for it). The bot opens no store before it left town and came back.
func TestSpecStoreRepricesUnsold(t *testing.T) {
	s := storeSelling(t)
	cands := storeCandidates(storeGoods()...)
	for i, rows := range [][]botwire.StoreRow{storeBoth(), storeRows126, storeRows117} {
		// The third unsold session is the last: its template is handed off.
		if next, want := s.storeRun(cands, rows, nil), i < 2; next != want {
			t.Fatalf("session %d: the bot asked for another store = %v, want %v", i+1, next, want)
		}
	}
	// Three unsold sessions in a row: nothing is listed, and no store opens.
	if frames := s.raw(storeSession); storeSome(frames) {
		t.Fatalf("the bot wrote %d store frames for loot given up to the NPC shop", len(frames))
	}
}

// Features: store.
//
// The bot opens no store for unsold loot before it left every store town and
// came back: a bot that stays in its town after a store reached its deadline
// writes no store frame for hours.
func TestSpecStoreWaitsForTheTownVisit(t *testing.T) {
	s := storeSelling(t)
	s.storeListed(storeCandidates(storeGoods()...), storeList(storeBoth()...))
	s.storeShown(1)
	s.storeQuitsAndStands(storeSession + time.Minute)
	if frames := s.raw(4 * time.Hour); storeSome(frames) {
		t.Fatalf("the bot wrote %d store frames without leaving town", len(frames))
	}
	s.feed(storeAt(storeFar))
	s.raw(time.Minute)
	s.feed(storeAt(botclient.Point{}))
	if _, ok := s.storePlayTo(storeRetry+time.Minute, storeManage); !ok {
		t.Fatal("the bot did not open again on its next town visit")
	}
}

// Features: store.
//
// A row that sold units keeps the price and the markup it sold at: the next
// list of the part left carries it at that markup, while the row that sold
// none is lowered, and a later unsold session lowers it from the kept markup,
// never from the session's. A row that sold in part is unsold no more: the
// run starts over, so it takes three more unsold sessions to hand it off.
//
// Five sessions of the skin and the sword at 140 %: both unsold (126 %), the
// skin sold in part at 126 % while the sword goes unsold again (117 %), then
// the skin unsold at the kept 126 % (listed 6), at 117 % (listed 5), at 111 %
// (listed 5), and handed off; the sword, unsold three sessions in a row, is
// handed off after the third.
func TestSpecStoreSoldInPartKeepsItsPrice(t *testing.T) {
	s := storeSelling(t)
	soldSkins := func(s *spec) {
		s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
			{State: botclient.ItemModified, Item: botclient.Item{ObjectID: 102, TemplateID: animalSkin, Count: 6, SubCategory: 5}},
		}})
	}
	skins6 := botclient.Item{ObjectID: 102, TemplateID: animalSkin, Count: 6, SubCategory: 5}
	for i, session := range []struct {
		goods  []botclient.Item
		rows   []botwire.StoreRow
		during func(*spec)
		// next is whether the bot asks for another store after this session.
		next bool
	}{
		{storeGoods(), storeBoth(), nil, true},
		{storeGoods(), storeRows126, soldSkins, true},
		{[]botclient.Item{skins6, storeGoods()[1]}, []botwire.StoreRow{{Object: 102, Count: 6, Price: 6}, {Object: 107, Count: 1, Price: 585}}, nil, true},
		{[]botclient.Item{skins6}, []botwire.StoreRow{{Object: 102, Count: 6, Price: 5}}, nil, true},
		{[]botclient.Item{skins6}, []botwire.StoreRow{{Object: 102, Count: 6, Price: 5}}, nil, false},
	} {
		if next := s.storeRun(storeCandidates(session.goods...), session.rows, session.during); next != session.next {
			t.Fatalf("session %d: the bot asked for another store = %v, want %v", i+1, next, session.next)
		}
	}
	if frames := s.raw(storeSession); storeSome(frames) {
		t.Fatalf("the bot wrote %d store frames for loot given up to the NPC shop", len(frames))
	}
}

// Features: store.
//
// A template the bot carries no more is forgotten at the next deadline: loot
// of it that comes later lists at the session's markup, not at the lowered
// one.
func TestSpecStoreForgetsWhatIsNoLongerCarried(t *testing.T) {
	s := storeSelling(t)
	cands := storeCandidates(storeGoods()...)
	if !s.storeRun(cands, storeBoth(), nil) {
		t.Fatal("no second session")
	}
	// The sword goes between the sessions; the skin, unsold again, goes on
	// to 117 %.
	s.feed(storeRemoved(107, stoneSwordID))
	skins := []botwire.StoreRow{{Object: 102, Count: 10, Price: 6}}
	if !s.storeRun(storeCandidates(storeGoods()[0]), skins, nil) {
		t.Fatal("no third session")
	}
	sword2 := botclient.Item{ObjectID: 120, TemplateID: stoneSwordID, Count: 1, BodySlot: 128}
	s.feed(itemGained(sword2.ObjectID, sword2.TemplateID, 1))
	rows := []botwire.StoreRow{{Object: 102, Count: 10, Price: 5}, {Object: 120, Count: 1, Price: 700}}
	if !s.storeRun(storeCandidates(storeGoods()[0], sword2), rows, nil) {
		t.Fatal("no fourth session")
	}
}
