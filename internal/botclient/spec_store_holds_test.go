package botclient_test

// The private store's specs of when a merchant opens none: the checks of an
// opening (store.go storeReady and tradeReady) and what its list may carry.
// The state is the server's as the bot sees it; the control of each is
// TestSpecStoreOpens, the same merchant with none of them.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Features: store.
//
// A merchant asks for no manage window while it is dead, in combat, flagged
// for PvP, with no room in its town or standing out of every store town, with
// no budget, no map of the world to price by, or with only loot it does not
// sell: what an NPC shop sells, what it wears, an item worth nothing at its
// reference price. The first row is the control: the merchant with none of them.
func TestSpecStoreHolds(t *testing.T) {
	arrows := botclient.Item{ObjectID: 105, TemplateID: 17, Count: 50, SubCategory: 5}
	thread := botclient.Item{ObjectID: 108, TemplateID: 1868, Count: 3, SubCategory: 5}
	worn := storeGoods()[1]
	worn.Equipped = true
	flagged := me(0, 10, 0)
	flagged.PvPFlag = 1
	for _, tt := range []struct {
		name  string
		edit  func(*botclient.BrainConfig)
		goods []botclient.Item
		evs   []botclient.Event
		opens bool
	}{
		{name: "control: nothing in the way", opens: true},
		{name: "dead", evs: []botclient.Event{botclient.Die{ObjectID: selfID}}},
		{name: "in combat", evs: []botclient.Event{botclient.AutoAttackStart{ObjectID: selfID}}},
		{name: "flagged for PvP", evs: []botclient.Event{flagged}},
		{name: "no room in the town", edit: func(c *botclient.BrainConfig) {
			c.Stores = botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 0, 150)
		}},
		{name: "out of every store town", evs: []botclient.Event{storeAt(storeFar)}},
		{name: "no budget", edit: func(c *botclient.BrainConfig) { c.Persona.Store.Budget = 0 }},
		{name: "no travel map", edit: func(c *botclient.BrainConfig) { c.Travel = nil }},
		{name: "no store registry", edit: func(c *botclient.BrainConfig) { c.Stores = nil }},
		{name: "loot an NPC shop sells", goods: []botclient.Item{arrows}},
		{name: "what it wears", goods: []botclient.Item{worn}},
		{name: "loot worth nothing at half its reference price", goods: []botclient.Item{thread}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			goods := tt.goods
			if goods == nil {
				goods = storeCarried()
			}
			s := newSpec(t, storeConfig(1000, tt.edit))
			s.enter(me(0, 10, 0), botclient.ItemList{Items: goods})
			s.feed(tt.evs...)
			frames := s.raw(3 * time.Minute)
			if _, asked := storeWrote(frames, storeManage); asked != tt.opens {
				t.Fatalf("the merchant asked for its manage window = %v, want %v", asked, tt.opens)
			}
		})
	}
}

// Features: store.
//
// The server keeps a sell store's list after the store closes and leaves its
// units out of the manage window's candidates: a unit it kept listed is a
// candidate again, a stack listed in part counts the units listed, and an
// item listed alone is a candidate at the reference price its row shows.
func TestSpecStoreRelistsWhatTheServerKept(t *testing.T) {
	s := storeAsks(t, storeConfig(1000, nil), storeCarried()...)
	s.feed(botclient.PrivateStoreManageListSell{
		OwnerID: selfID,
		Candidates: []botclient.StoreItem{
			{Type2: 5, ObjectID: 102, TemplateID: animalSkin, Count: 6, Price: storeSkinRef, ReferencePrice: storeSkinRef},
		},
		Listed: []botclient.StoreItem{
			{Type2: 5, ObjectID: 102, TemplateID: animalSkin, Count: 4, Price: 7, ReferencePrice: storeSkinRef},
			{ObjectID: 107, TemplateID: stoneSwordID, Count: 1, BodySlot: 128, Price: 700, ReferencePrice: storeSwordRef},
		},
	})
	if _, ok := s.storePlayTo(time.Minute, storeList(storeBoth()...)); !ok {
		t.Fatal("the listed rows were not candidates again")
	}
}

// Features: store, combat.
//
// An attack that finds the store already closed (sold out) needs no quit: the
// bot, still seated, stands up by rule "store".
func TestSpecStoreAttackedAfterItClosed(t *testing.T) {
	s := storeOpens(t, storeConfig(1000, nil), storeBoth(), storeCarried()...)
	s.storeShown(0)
	s.feed(attacked(100)...)
	frames, ok := s.storePlayTo(10*time.Second, storeStand)
	if !ok {
		t.Fatal("the bot did not stand up from its closed store")
	}
	if rule, _ := storeWrote(frames, storeStand); rule != storeRule {
		t.Fatalf("stand-up written by rule %q, want %q", rule, storeRule)
	}
	if _, quit := storeWrote(frames, storeQuit); quit {
		t.Fatal("the bot quit a store that had closed")
	}
}
