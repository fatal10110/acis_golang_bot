package botclient

import (
	"maps"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestLowerMarkup checks the repricing of an unsold row (#945): a third of
// the way left to the NPC buy-back price (100 %) off each session, never
// under it.
func TestLowerMarkup(t *testing.T) {
	tests := []struct{ in, want int }{
		{in: 150, want: 133},
		{in: 140, want: 126},
		{in: 126, want: 117},
		{in: 117, want: 111},
		{in: 102, want: 101},
		{in: 101, want: 100},
		{in: 100, want: 100},
		// A markup configured under buy-back is not raised.
		{in: 90, want: 90},
	}
	for _, tt := range tests {
		if got := lowerMarkup(tt.in); got != tt.want {
			t.Errorf("lowerMarkup(%d) = %d, want %d", tt.in, got, tt.want)
		}
	}
	for _, ref := range []int32{2, 10, 999, 1000, 1 << 30} {
		m := 150
		for range 30 {
			m = lowerMarkup(m)
			if p := markupPrice(ref, m); p < ref/2 {
				t.Fatalf("markupPrice(%d, %d) = %d, under the buy-back %d", ref, m, p, ref/2)
			}
		}
		if p := markupPrice(ref, m); p != ref/2 && ref/2 > 0 {
			t.Errorf("markupPrice(%d) after 30 sessions = %d, want the buy-back %d", ref, p, ref/2)
		}
	}
}

// TestStoreExpire checks a loot store's work at its deadline: unsold rows
// remembered at a lower markup and repriced, sold ones forgotten, the
// third unsold session handing a template off, and the town visit wait.
func TestStoreExpire(t *testing.T) {
	sold := func(changes ...ItemChange) func(b *Brain) {
		return func(b *Brain) { b.world.Apply(InventoryUpdate{Changes: changes}, t0) }
	}
	tests := []struct {
		name   string
		setup  func(b *Brain)
		unsold map[int32]unsoldLoot
		want   map[int32]unsoldLoot
		// wantPrices are the prices kept for the next list.
		wantPrices map[int32]int32
		wantAway   bool
	}{
		{
			name:       "first unsold session",
			want:       map[int32]unsoldLoot{animalSkin: {markup: 126, sessions: 1}, stoneSword: {markup: 126, sessions: 1}},
			wantPrices: map[int32]int32{},
			wantAway:   true,
		},
		{
			name:       "a sold row is forgotten",
			setup:      sold(ItemChange{State: ItemRemoved, Item: swordLoot}),
			unsold:     map[int32]unsoldLoot{stoneSword: {markup: 126, sessions: 1}},
			want:       map[int32]unsoldLoot{animalSkin: {markup: 126, sessions: 1}},
			wantPrices: map[int32]int32{stoneSword: 700},
			wantAway:   true,
		},
		{
			name:       "a row sold in part keeps its price and markup",
			setup:      sold(ItemChange{State: ItemModified, Item: Item{ObjectID: 102, TemplateID: animalSkin, Count: 4, SubCategory: 5}}),
			unsold:     map[int32]unsoldLoot{animalSkin: {markup: 117, sessions: 2}},
			want:       map[int32]unsoldLoot{animalSkin: {markup: 117}, stoneSword: {markup: 126, sessions: 1}},
			wantPrices: map[int32]int32{animalSkin: 7},
			wantAway:   true,
		},
		{
			// After the partial sale above, the next unsold session lowers
			// the markup it sold at, never the session's 140 again.
			name:       "an unsold session after a partial sale lowers its sold markup",
			unsold:     map[int32]unsoldLoot{animalSkin: {markup: 117}},
			want:       map[int32]unsoldLoot{animalSkin: {markup: 111, sessions: 1}, stoneSword: {markup: 126, sessions: 1}},
			wantPrices: map[int32]int32{},
			wantAway:   true,
		},
		{
			name:       "the third unsold session hands off",
			unsold:     map[int32]unsoldLoot{animalSkin: {markup: 117, sessions: 2}},
			want:       map[int32]unsoldLoot{animalSkin: {markup: 111, sessions: 3}, stoneSword: {markup: 126, sessions: 1}},
			wantPrices: map[int32]int32{},
			wantAway:   true,
		},
		{
			name:       "a template no longer carried is forgotten",
			unsold:     map[int32]unsoldLoot{thread: {markup: 126, sessions: 1}},
			want:       map[int32]unsoldLoot{animalSkin: {markup: 126, sessions: 1}, stoneSword: {markup: 126, sessions: 1}},
			wantPrices: map[int32]int32{},
			wantAway:   true,
		},
		{
			name:       "a released valuable's row keeps its own rules",
			setup:      func(b *Brain) { b.store.valuables = []listedValuable{{row: storeRow{Object: 107}}} },
			want:       map[int32]unsoldLoot{animalSkin: {markup: 126, sessions: 1}},
			wantPrices: map[int32]int32{stoneSword: 700},
			wantAway:   true,
		},
		{
			name:       "a workshop's store of products does not expire",
			setup:      func(b *Brain) { b.store.products = true },
			wantPrices: map[int32]int32{animalSkin: 7, stoneSword: 700},
		},
		{
			name:       "a store not open does not expire",
			setup:      func(b *Brain) { b.store.step = storeQuit },
			wantPrices: map[int32]int32{animalSkin: 7, stoneSword: 700},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newStoreBrain(t, 1000, adenaStack(10), skinLoot, swordLoot)
			st := &b.store
			st.step, st.markup = storeOpen, 140
			st.prices = map[int32]int32{animalSkin: 7, stoneSword: 700}
			st.unsold = maps.Clone(tt.unsold)
			b.setListed([]storeRow{{Object: 102, Count: 10, Price: 7}, {Object: 107, Count: 1, Price: 700}})
			if tt.setup != nil {
				tt.setup(b)
			}
			b.expireStore()
			if !maps.Equal(st.unsold, tt.want) {
				t.Errorf("unsold = %v, want %v", st.unsold, tt.want)
			}
			if !maps.Equal(st.prices, tt.wantPrices) {
				t.Errorf("prices = %v, want %v", st.prices, tt.wantPrices)
			}
			if st.awayFromTown != tt.wantAway {
				t.Errorf("awayFromTown = %v, want %v", st.awayFromTown, tt.wantAway)
			}
		})
	}
}

// TestStoreHandedOff checks a template the store gave up after
// storeUnsoldSessions unsold sessions: no store lists or opens for it, it
// stays junk for the NPC shop errand, and other loot still lists.
func TestStoreHandedOff(t *testing.T) {
	b := newStoreBrain(t, 1000, adenaStack(10), skinLoot)
	b.store.unsold = map[int32]unsoldLoot{animalSkin: {markup: 111, sessions: storeUnsoldSessions}}
	if b.storeSells(skinLoot) {
		t.Error("storeSells(skin) after 3 unsold sessions, want it handed off")
	}
	if b.storeReady(at(time.Hour)) {
		t.Error("storeReady with only handed-off loot, want no opening")
	}
	if _, ok := b.junk()[skinLoot.ObjectID]; !ok {
		t.Error("junk misses the handed-off skin, want the NPC shop errand to sell it")
	}
	b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: swordLoot}}}, t0)
	b.store.step = storeAskManage
	b.storeManageList(PrivateStoreManageListSell{OwnerID: selfID, Candidates: []StoreItem{skinCand, swordCand}})
	if got := b.storeRows(); len(got) != 1 || got[0] != (storeRow{Object: 107, Count: 1, Price: 700}) {
		t.Errorf("storeRows = %v, want only the sword at 700", got)
	}
	b.store.unsold[animalSkin] = unsoldLoot{markup: 126, sessions: 1}
	if p := b.lootPrice(animalSkin, 10); p != 6 {
		t.Errorf("lootPrice(skin) at a 126 markup = %d, want 6", p)
	}
	if p, ok := b.tradePrice(skinLoot); !ok || p != 6 {
		t.Errorf("tradePrice(skin) = %d, %v, want the store's repriced 6", p, ok)
	}
}

// TestStoreIterates runs a merchant's bounded session (#945): its store
// quits at the deadline, the bot stands up and opens no other store in
// town past Retry; once it left town and came back it opens again, the
// unsold skin listed at the lowered markup.
func TestStoreIterates(t *testing.T) {
	const deadline = 10*time.Minute + 5*time.Second
	const over = deadline + 4*time.Second
	b := newStoreBrain(t, 1000, adenaStack(10), skinLoot)
	b.persona.Store.SessionMin, b.persona.Store.SessionMax = 10*time.Minute, 10*time.Minute
	b.world.Self.Sitting = true
	runTrainerSteps(t, b, storeSessionSteps())
	manage := PrivateStoreManageListSell{OwnerID: selfID, Adena: 10, Candidates: []StoreItem{skinCand}}
	runTrainerSteps(t, b, []trainerStep{
		{name: "quit at the deadline", at: deadline, wantRule: "store", wantKind: actStoreQuit, wantPayload: botwire.EncodeRequestPrivateStoreQuitSell()},
		{name: "stand up", at: deadline + 2*time.Second, setup: func(b *Brain) { b.world.Self.StoreType = 0 }, wantRule: "store", wantKind: actSitStand},
		{name: "wait for the stand", at: deadline + 3*time.Second, wantRule: "store"},
		{name: "stood: session over", at: over, events: []Event{ChangeWaitType{ObjectID: selfID, Type: WaitStanding}}},
		{name: "Retry over, still in town: no store", at: over + 6*time.Minute},
		{name: "out of town", at: over + 7*time.Minute, events: []Event{TeleportToLocation{ObjectID: selfID, Pos: Point{X: 10000}}}},
		{name: "back in town: open", at: over + 8*time.Minute, events: []Event{TeleportToLocation{ObjectID: selfID, Pos: Point{}}}, wantRule: "store", wantKind: actStoreManage},
		{name: "title", at: over + 8*time.Minute + time.Second, events: []Event{manage}, wantRule: "store", wantKind: actStoreTitle},
		{
			// 1.26 times the buy-back of 5, down from 1.4 times.
			name: "list the unsold skin cheaper", at: over + 8*time.Minute + 2*time.Second, wantRule: "store", wantKind: actStoreList,
			wantPayload: botwire.EncodeSetPrivateStoreListSell(false, []storeRow{{Object: 102, Count: 10, Price: 6}}),
		},
	})
	if got, want := b.store.unsold[animalSkin], (unsoldLoot{markup: 126, sessions: 1}); got != want {
		t.Errorf("unsold skin = %+v, want %+v", got, want)
	}
}
