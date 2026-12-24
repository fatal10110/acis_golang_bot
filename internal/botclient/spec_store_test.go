package botclient_test

// The private store's specs (docs/plan.md "merchant (PR4)", rule "store"):
// the merchant's sell store of its loot, seen from outside. The bot asks for
// the manage window, titles the store, lists priced rows, and holds the
// seat until the store sells out, closes, is attacked, or reaches its
// deadline, then quits and stands up. The server is scripted: the specs feed
// the manage list, and the UserInfo and ChangeWaitType that show the store
// open or closed.
//
// The store's frames have no decoder in the suite (botwire.DecodeClientPacket
// knows none of them), so a spec compares the bytes written with what the
// encoders make of the frame it expects, with the rule that wrote each.
//
// Pacing: one frame a step, each step waits for its answer or the reply
// timeout, and a failed opening waits Persona.Store.Retry before the next
// (store.go); the suite's limits check runs over every frame.

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The store specs' cast: the rule, the reference prices of the loot the
// store fixtures carry (SessionStoreTravel's), and the markup every store
// spec fixes (Persona.Store.MinMarkup == MaxMarkup).
const (
	storeRule     = "store"
	storeSkinRef  = 10
	storeSwordRef = 1000
	storeMarkup   = 140
	// storeRetry is the merchant's wait after a store closed or failed.
	storeRetry = 30 * time.Second
	// storeSession is the deadline length of the specs that fix one.
	storeSession = 20 * time.Minute
)

// storeConfig is a merchant of budget at the origin of a town: markup fixed,
// SessionStoreTravel's shop and prices, a registry of that one town, and
// edit applied last.
func storeConfig(budget int64, edit func(*botclient.BrainConfig)) botclient.BrainConfig {
	cfg := specConfig()
	p := &cfg.Persona.Store
	p.Budget, p.MinMarkup, p.MaxMarkup, p.Retry = budget, storeMarkup, storeMarkup, storeRetry
	cfg.Travel, cfg.Stores = botclient.SessionStoreTravel(), botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150)
	if edit != nil {
		edit(&cfg)
	}
	return cfg
}

// storeCandidates is the manage list's candidates for goods: each item with
// its reference price (the manage window's price field).
func storeCandidates(goods ...botclient.Item) []botclient.StoreItem {
	refs := map[int32]int32{animalSkin: storeSkinRef, stoneSwordID: storeSwordRef}
	var out []botclient.StoreItem
	for _, it := range goods {
		out = append(out, botclient.StoreItem{
			Type2: int32(it.SubCategory), ObjectID: it.ObjectID, TemplateID: it.TemplateID, Count: it.Count,
			BodySlot: it.BodySlot, Price: refs[it.TemplateID], ReferencePrice: refs[it.TemplateID],
		})
	}
	return out
}

// stoneSwordID is the Stone Sword of SessionStoreGoods.
const stoneSwordID int32 = 2370

// The store frames a spec expects.
var (
	storeManage = botwire.EncodeRequestPrivateStoreManageSell()
	storeQuit   = botwire.EncodeRequestPrivateStoreQuitSell()
	storeStand  = botwire.EncodeRequestActionUse(botwire.ActionSitStand)
)

// storeList is the SetPrivateStoreListSell of rows, not packaged.
func storeList(rows ...botwire.StoreRow) []byte {
	return botwire.EncodeSetPrivateStoreListSell(false, rows)
}

// storeTitle is the SetPrivateStoreMsgSell of the default title.
func storeTitle() []byte {
	return botwire.EncodeSetPrivateStoreMsgSell(botclient.DefaultPersona().Store.Title)
}

// storeWrote returns the rule of the first frame of frames equal to want.
func storeWrote(frames []botclient.Sent, want []byte) (string, bool) {
	for _, f := range frames {
		if bytes.Equal(f.Frame, want) {
			return f.Rule, true
		}
	}
	return "", false
}

// storeCount is how many of frames equal want.
func storeCount(frames []botclient.Sent, want []byte) int {
	n := 0
	for _, f := range frames {
		if bytes.Equal(f.Frame, want) {
			n++
		}
	}
	return n
}

// storeSome reports whether frames hold a frame of the store's own: any of
// the store kinds' frames, by the rule that writes them.
func storeSome(frames []botclient.Sent) bool {
	for _, f := range frames {
		if f.Rule == storeRule {
			return true
		}
	}
	return false
}

// storePlayTo plays s on in steps of a second, up to within, until a frame
// equal want was written, and returns every frame written on the way.
func (s *spec) storePlayTo(within time.Duration, want []byte) ([]botclient.Sent, bool) {
	s.t.Helper()
	var all []botclient.Sent
	for elapsed := time.Duration(0); elapsed < within; elapsed += time.Second {
		all = append(all, s.raw(time.Second)...)
		if _, ok := storeWrote(all, want); ok {
			return all, true
		}
	}
	return all, false
}

// storeAsks enters a merchant carrying goods, plays it on until it asks for
// the manage window, and returns the spec. It fails the spec when it never
// does.
func storeAsks(t *testing.T, cfg botclient.BrainConfig, goods ...botclient.Item) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(me(0, 10, 0), botclient.ItemList{Items: goods})
	frames, ok := s.storePlayTo(time.Minute, storeManage)
	if !ok {
		t.Fatal("the merchant never asked for its manage window")
	}
	if rule, _ := storeWrote(frames, storeManage); rule != storeRule {
		t.Fatalf("manage window asked by rule %q, want %q", rule, storeRule)
	}
	return s
}

// storeListed plays a merchant through the manage list to its list going out
// and returns the frames of the step, from the manage window's answer on.
func (s *spec) storeListed(candidates []botclient.StoreItem, list []byte) []botclient.Sent {
	s.t.Helper()
	s.feed(botclient.PrivateStoreManageListSell{OwnerID: selfID, Candidates: candidates})
	frames, ok := s.storePlayTo(time.Minute, list)
	if !ok {
		s.t.Fatalf("the list %x never went out, frames %d", list, len(frames))
	}
	return frames
}

// storeShown has the server show the bot in a store of type typ and seated
// (typ 0: the store closed, the bot seated still).
func (s *spec) storeShown(typ uint8) {
	s.t.Helper()
	self := me(0, 10, 0)
	self.StoreType = typ
	s.feed(self, botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting})
}

// storeOpens plays a merchant of goods through a whole opening: the
// manage window, the title, the list rows, the store shown open.
func storeOpens(t *testing.T, cfg botclient.BrainConfig, rows []botwire.StoreRow, goods ...botclient.Item) *spec {
	t.Helper()
	s := storeAsks(t, cfg, goods...)
	s.storeListed(storeCandidates(goods...), storeList(rows...))
	s.storeShown(1)
	if q := s.raw(time.Second); storeSome(q) {
		t.Fatalf("an open store wrote %d frames at once", len(q))
	}
	return s
}

// storeGoods is the merchant's loot: Animal Skin x10 (object 102) and a Stone
// Sword (object 107), SessionStoreGoods' without its adena.
func storeGoods() []botclient.Item { return botclient.SessionStoreGoods()[1:] }

// storeBoth are the rows of a store listing both of storeGoods: skin
// 140 % of half 10 is 7, the sword 140 % of half 1000 is 700.
func storeBoth() []botwire.StoreRow {
	return []botwire.StoreRow{{Object: 102, Count: 10, Price: 7}, {Object: 107, Count: 1, Price: 700}}
}

// Features: store.
//
// A merchant carrying loot an NPC shop does not sell, with a budget, in a
// town of the registry, opens a sell store by asking for the manage window,
// titling it and listing the rows its manage list offered, each at the
// session's markup of half the reference price, all by rule "store". It holds
// the seat once the server shows the store open: nothing more is sent, and
// the registry shows one store open.
func TestSpecStoreOpens(t *testing.T) {
	cfg := storeConfig(1000, nil)
	s := storeOpens(t, cfg, storeBoth(), storeGoods()...)
	if cfg.Stores.Open() != 1 {
		t.Fatalf("the registry shows %d stores open, want 1", cfg.Stores.Open())
	}
	if frames := s.raw(10 * time.Minute); storeSome(frames) {
		t.Fatalf("the open store wrote %d frames in ten minutes, want none", len(frames))
	}
}

// Features: store.
//
// The store lists what its budget buys, at most Persona.Store.MaxRows rows,
// of what the bot carries and does not wear, and priced per template: the budget caps the units of a row and drops the
// rows after it, and a row cap drops the rest of the manage list's
// candidates. The title goes out before the list.
func TestSpecStoreRows(t *testing.T) {
	skins2 := botclient.Item{ObjectID: 103, TemplateID: animalSkin, Count: 4, SubCategory: 5}
	worn := storeGoods()[1]
	worn.Equipped = true
	for _, tt := range []struct {
		name    string
		budget  int64
		maxRows int
		goods   []botclient.Item
		// extra are candidates of the manage list the bot does not carry.
		extra []botclient.StoreItem
		rows  []botwire.StoreRow
	}{
		{"the budget covers every row", 1000, 4, storeGoods(), nil, storeBoth()},
		{"the budget caps a row's units, then drops the rest", 50, 4, storeGoods(), nil, []botwire.StoreRow{{Object: 102, Count: 7, Price: 7}}},
		{"the budget left after a row cannot buy the next", 100, 4, storeGoods(), nil, []botwire.StoreRow{{Object: 102, Count: 10, Price: 7}}},
		{"the row cap", 1000, 1, storeGoods(), nil, []botwire.StoreRow{{Object: 102, Count: 10, Price: 7}}},
		{
			"two objects of one template price alike", 1000, 4,
			[]botclient.Item{storeGoods()[0], skins2},
			nil,
			[]botwire.StoreRow{{Object: 102, Count: 10, Price: 7}, {Object: 103, Count: 4, Price: 7}},
		},
		{
			"a candidate it does not carry, and one it wears", 1000, 4,
			[]botclient.Item{storeGoods()[0], worn},
			[]botclient.StoreItem{{ObjectID: 999, TemplateID: animalSkin, Count: 5, Price: storeSkinRef, ReferencePrice: storeSkinRef}},
			[]botwire.StoreRow{{Object: 102, Count: 10, Price: 7}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := storeConfig(tt.budget, func(c *botclient.BrainConfig) { c.Persona.Store.MaxRows = tt.maxRows })
			s := storeAsks(t, cfg, tt.goods...)
			frames := s.storeListed(append(storeCandidates(tt.goods...), tt.extra...), storeList(tt.rows...))
			title, ok := storeWrote(frames, storeTitle())
			if !ok || title != storeRule {
				t.Fatalf("title written %v by rule %q, want rule %q", ok, title, storeRule)
			}
			if rule, _ := storeWrote(frames, storeList(tt.rows...)); rule != storeRule {
				t.Fatalf("list written by rule %q, want %q", rule, storeRule)
			}
		})
	}
}

// Features: store.
//
// A title the server drops silently (over 29 UTF-16 units) is not sent, and
// neither is an empty one: the list goes out untitled. A title of exactly 29
// units goes out.
func TestSpecStoreTitle(t *testing.T) {
	for _, tt := range []struct {
		name  string
		title string
		sent  bool
	}{
		{"the default title", "Loot for sale", true},
		{"29 units", strings.Repeat("a", 29), true},
		{"30 units", strings.Repeat("a", 30), false},
		{"15 emoji of two units each (30)", strings.Repeat("\U0001F600", 15), false},
		{"empty", "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := storeConfig(1000, func(c *botclient.BrainConfig) { c.Persona.Store.Title = tt.title })
			s := storeAsks(t, cfg, storeGoods()...)
			frames := s.storeListed(storeCandidates(storeGoods()...), storeList(storeBoth()...))
			_, sent := storeWrote(frames, botwire.EncodeSetPrivateStoreMsgSell(tt.title))
			if sent != tt.sent {
				t.Fatalf("title %q sent = %v, want %v", tt.title, sent, tt.sent)
			}
		})
	}
}
