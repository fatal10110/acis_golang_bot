package botclient_test

// The private store's specs of how a session ends: an opening that fails, a
// store the server closes (sold out, a teleport), an attack, the deadline,
// and a call away (docs/plan.md "merchant (PR4)"). The next opening waits
// Persona.Store.Retry in each case.

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// storeCarried is the merchant's goods with their adena: SessionStoreGoods.
func storeCarried() []botclient.Item { return botclient.SessionStoreGoods() }

// storeAt is the bot's own character at pos, standing or seated as the server
// last said.
func storeAt(pos botclient.Point) botclient.UserInfo {
	u := me(0, 10, 0)
	u.Pos = pos
	return u
}

// storeStands has the server show the bot standing, outside any store.
func (s *spec) storeStands() {
	s.t.Helper()
	s.feed(me(0, 10, 0), botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitStanding})
}

// storeReplyBound is the bound of a quit the bot owes its own decision, not
// the opening's reply timeout (5 s): a list the server refused with a second
// manage list is quit at the next decision.
const storeReplyBound = 3 * time.Second

// storeOnly fails unless every frame of rule "store" among frames is one of
// allowed: a list, or any frame, the opening should not have written is
// caught by its absence from them.
func storeOnly(t *testing.T, frames []botclient.Sent, allowed ...[]byte) {
	t.Helper()
	for _, f := range frames {
		if f.Rule != storeRule {
			continue
		}
		if !slices.ContainsFunc(allowed, func(a []byte) bool { return bytes.Equal(a, f.Frame) }) {
			t.Fatalf("the bot wrote the store frame %x, not one of the %d it may", f.Frame, len(allowed))
		}
	}
}

// storeRetryHolds checks that the bot writes no frame of the store's for the
// wait Persona.Store.Retry leaves after a quit, and asks for the manage
// window again within the bound after it: the Retry's end, the standing up
// and the settle.
func (s *spec) storeRetryHolds() {
	s.t.Helper()
	if frames := s.raw(storeRetry - 3*time.Second); storeSome(frames) {
		s.t.Fatalf("the bot wrote %d store frames within its Retry, want none", len(frames))
	}
	if _, ok := s.storePlayTo(30*time.Second, storeManage); !ok {
		s.t.Fatal("the bot asked for no manage window after its Retry")
	}
}

// Features: store.
//
// An opening the server does not carry through is taken down with the quit,
// by rule "store", and no other opening starts before Retry: no manage list
// within the reply timeout, a second manage list once the list went out (the
// server refusing a row), a store never shown open, and a manage list with
// nothing to list (the title goes out, no list).
func TestSpecStoreOpeningFails(t *testing.T) {
	asks := func(t *testing.T, goods ...botclient.Item) *spec {
		return storeAsks(t, storeConfig(1000, nil), goods...)
	}
	for _, tt := range []struct {
		name string
		// bound is how long the quit may take: the reply timeout where the
		// bot waits for an answer that never comes, a few seconds where
		// the server refused the list.
		bound time.Duration
		play  func(t *testing.T) *spec
	}{
		{"no manage list", 30 * time.Second, func(t *testing.T) *spec { return asks(t, storeCarried()...) }},
		{"a manage list after the list went out", storeReplyBound, func(t *testing.T) *spec {
			s := asks(t, storeCarried()...)
			s.storeListed(storeCandidates(storeGoods()...), storeList(storeBoth()...))
			s.feed(botclient.PrivateStoreManageListSell{OwnerID: selfID, Candidates: storeCandidates(storeGoods()...)})
			return s
		}},
		{"the store never shown", 30 * time.Second, func(t *testing.T) *spec {
			s := asks(t, storeCarried()...)
			s.storeListed(storeCandidates(storeGoods()...), storeList(storeBoth()...))
			return s
		}},
		{"nothing to list", 30 * time.Second, func(t *testing.T) *spec {
			s := asks(t, storeCarried()...)
			s.feed(botclient.PrivateStoreManageListSell{OwnerID: selfID})
			return s
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := tt.play(t)
			frames, ok := s.storePlayTo(tt.bound, storeQuit)
			if !ok {
				t.Fatalf("no quit within %s, %d frames", tt.bound, len(frames))
			}
			if tt.name == "nothing to list" {
				// The title goes out and no list: the empty list is not sent.
				if _, titled := storeWrote(frames, storeTitle()); !titled {
					t.Fatal("the bot did not title a store with nothing to list")
				}
				storeOnly(t, frames, storeManage, storeTitle(), storeQuit)
			}
			if rule, _ := storeWrote(frames, storeQuit); rule != storeRule {
				t.Fatalf("quit written by rule %q, want %q", rule, storeRule)
			}
			if storeCount(frames, storeList(storeBoth()...)) > 1 {
				t.Fatal("the list went out twice")
			}
			s.storeRetryHolds()
		})
	}
}

// Features: store.
//
// A manage list for another player's window is not the bot's: the opening
// waits for its own, and quits when it never comes.
func TestSpecStoreAnotherOwnersList(t *testing.T) {
	s := storeAsks(t, storeConfig(1000, nil), storeCarried()...)
	s.feed(botclient.PrivateStoreManageListSell{OwnerID: selfID + 1, Candidates: storeCandidates(storeGoods()...)})
	frames := s.raw(10 * time.Second)
	if _, titled := storeWrote(frames, storeTitle()); titled {
		t.Fatal("the bot titled its store on another owner's manage list")
	}
	if _, quit := storeWrote(frames, storeQuit); !quit {
		t.Fatal("the bot did not give up the opening whose manage list never came")
	}
}

// Features: store.
//
// A store the server closes while the bot holds it open (every row sold, or
// a teleport) ends the session with no quit: the bot stays seated, the
// registry gets its place back, and the next opening waits for Retry, then
// stands up first. What sold counts against the budget: the next list is cut
// to what is left of it.
func TestSpecStoreClosedByTheServer(t *testing.T) {
	skin2 := botclient.Item{ObjectID: 110, TemplateID: animalSkin, Count: 10, SubCategory: 5}
	soldOut := func(s *spec) {
		s.storeShown(0)
		// Both rows sold: their objects go and 770 adena comes; then
		// another skin stack drops.
		adena := botclient.SessionStoreGoods()[0]
		adena.Count += 770
		s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
			{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: 102, TemplateID: animalSkin}},
			{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: 107, TemplateID: stoneSwordID}},
			{State: botclient.ItemModified, Item: adena},
		}})
		s.feed(itemGained(skin2.ObjectID, skin2.TemplateID, skin2.Count))
	}
	// The server closes a teleported store and sends nothing: only the
	// teleport reaches the bot, whose world takes it for the close (a
	// teleport leaves the character out of its store), so the registry's
	// place is back within the bot's next decisions with no UserInfo and no
	// frame of the store's.
	teleported := func(s *spec, reg *botclient.StoreRegistry) {
		s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 20000}})
		if frames := s.raw(10 * time.Second); storeSome(frames) {
			s.t.Fatalf("the bot wrote %d store frames on a teleport that closed its store", len(frames))
		}
		if reg.Open() != 0 {
			s.t.Fatalf("%d stores still open in the registry 10 s after the teleport", reg.Open())
		}
	}
	for _, tt := range []struct {
		name string
		end  func(*spec, *botclient.StoreRegistry)
		// next is what the next list holds: the budget of 800 less the
		// 770 that sold leaves 30, four skins of 7.
		next []botclient.Item
		rows []botwire.StoreRow
	}{
		{"sold out", func(s *spec, _ *botclient.StoreRegistry) { soldOut(s) }, []botclient.Item{skin2}, []botwire.StoreRow{{Object: 110, Count: 4, Price: 7}}},
		{"a teleport", teleported, storeGoods(), storeBoth()},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := storeConfig(800, nil)
			s := storeOpens(t, cfg, storeBoth(), storeCarried()...)
			tt.end(s, cfg.Stores)
			// Nothing of the store's goes out on the news alone: the
			// teleport quits no store the server closed.
			if frames := s.raw(time.Second); storeSome(frames) {
				t.Fatalf("the bot wrote %d store frames on the news of the close", len(frames))
			}
			s.feed(storeAt(botclient.Point{}))
			frames := s.raw(storeRetry - 10*time.Second)
			if _, quit := storeWrote(frames, storeQuit); quit {
				t.Fatal("the bot quit a store the server closed")
			}
			if storeSome(frames) {
				t.Fatalf("the bot wrote %d store frames within Retry of the close", len(frames))
			}
			if cfg.Stores.Open() != 0 {
				t.Fatalf("%d stores still open in the registry", cfg.Stores.Open())
			}
			if _, ok := s.storePlayTo(30*time.Second, storeStand); !ok {
				t.Fatal("the seated bot did not stand up to open again")
			}
			s.storeStands()
			// It lets the stand-up settle (storeStandSettle, 3 s) before it asks.
			if frames := s.raw(2 * time.Second); storeSome(frames) {
				t.Fatalf("the bot wrote %d store frames within 2 s of standing up", len(frames))
			}
			if _, ok := s.storePlayTo(30*time.Second, storeManage); !ok {
				t.Fatal("the bot did not ask for its manage window once standing")
			}
			s.storeListed(storeCandidates(tt.next...), storeList(tt.rows...))
		})
	}
}
