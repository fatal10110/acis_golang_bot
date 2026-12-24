package store

import (
	"maps"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestExpire holds the work at the deadline: an unsold row is lowered a third of the way to 100 percent, a sold one
// keeps its price and starts its run over, a template no longer carried is forgotten with its price (#1488), and
// only an open sell store of loot expires.
func TestExpire(t *testing.T) {
	sold := func(changes ...botclient.ItemChange) func(r *rig) {
		return func(r *rig) { r.w.Apply(botclient.InventoryUpdate{Changes: changes}, t0) }
	}
	tests := []struct {
		name       string
		setup      func(r *rig)
		unsold     map[int32]unsoldLoot
		want       map[int32]unsoldLoot
		wantPrices map[int32]int32
		wantAway   bool
	}{
		{
			name:       "first unsold session",
			want:       map[int32]unsoldLoot{skinID: {markup: 126, sessions: 1}, swordID: {markup: 126, sessions: 1}},
			wantPrices: map[int32]int32{}, wantAway: true,
		},
		{
			name:       "a sold row is forgotten with its price",
			setup:      sold(botclient.ItemChange{State: botclient.ItemRemoved, Item: swordLoot}),
			unsold:     map[int32]unsoldLoot{swordID: {markup: 126, sessions: 1}},
			want:       map[int32]unsoldLoot{skinID: {markup: 126, sessions: 1}},
			wantPrices: map[int32]int32{}, wantAway: true,
		},
		{
			name:       "a sold row of a template never unsold is forgotten with its price",
			setup:      sold(botclient.ItemChange{State: botclient.ItemRemoved, Item: swordLoot}),
			want:       map[int32]unsoldLoot{skinID: {markup: 126, sessions: 1}},
			wantPrices: map[int32]int32{}, wantAway: true,
		},
		{
			name:       "a row sold in part keeps its price and markup",
			setup:      sold(botclient.ItemChange{State: botclient.ItemModified, Item: botclient.Item{ObjectID: skinObj, TemplateID: skinID, Count: 4, SubCategory: 5}}),
			unsold:     map[int32]unsoldLoot{skinID: {markup: 117, sessions: 2}},
			want:       map[int32]unsoldLoot{skinID: {markup: 117}, swordID: {markup: 126, sessions: 1}},
			wantPrices: map[int32]int32{skinID: 7}, wantAway: true,
		},
		{
			// After the partial sale above, the next unsold session lowers the markup it sold at, never the
			// session's 140 again.
			name:       "an unsold session after a partial sale lowers its sold markup",
			unsold:     map[int32]unsoldLoot{skinID: {markup: 117}},
			want:       map[int32]unsoldLoot{skinID: {markup: 111, sessions: 1}, swordID: {markup: 126, sessions: 1}},
			wantPrices: map[int32]int32{}, wantAway: true,
		},
		{
			name:       "the third unsold session hands off",
			unsold:     map[int32]unsoldLoot{skinID: {markup: 117, sessions: 2}},
			want:       map[int32]unsoldLoot{skinID: {markup: 111, sessions: 3}, swordID: {markup: 126, sessions: 1}},
			wantPrices: map[int32]int32{}, wantAway: true,
		},
		{
			name:       "a template no longer carried is forgotten",
			unsold:     map[int32]unsoldLoot{threadID: {markup: 126, sessions: 1}},
			want:       map[int32]unsoldLoot{skinID: {markup: 126, sessions: 1}, swordID: {markup: 126, sessions: 1}},
			wantPrices: map[int32]int32{}, wantAway: true,
		},
		{
			name:       "a price of a template no longer carried is forgotten",
			setup:      func(r *rig) { r.s.prices[threadID] = 1 },
			want:       map[int32]unsoldLoot{skinID: {markup: 126, sessions: 1}, swordID: {markup: 126, sessions: 1}},
			wantPrices: map[int32]int32{}, wantAway: true,
		},
		{
			name:       "a released valuable's row keeps its own rules",
			setup:      func(r *rig) { r.s.valuables = []listedRow{{row: Row{Object: swordObj}}} },
			want:       map[int32]unsoldLoot{skinID: {markup: 126, sessions: 1}},
			wantPrices: map[int32]int32{swordID: 700}, wantAway: true,
		},
		{
			name:       "a workshop's store of products does not expire",
			setup:      func(r *rig) { r.s.products = true },
			wantPrices: map[int32]int32{skinID: 7, swordID: 700},
		},
		{
			name:       "a buy store does not expire",
			setup:      func(r *rig) { r.s.kind = Buy },
			wantPrices: map[int32]int32{skinID: 7, swordID: 700},
		},
		{
			name:       "a store not open does not expire",
			setup:      func(r *rig) { r.s.setStep(quit) },
			wantPrices: map[int32]int32{skinID: 7, swordID: 700},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, 1000, adena(10), skinLoot, swordLoot)
			s := r.s
			s.setStep(open)
			s.markup = 140
			s.prices = map[int32]int32{skinID: 7, swordID: 700}
			s.unsold = maps.Clone(tt.unsold)
			s.setListed([]Row{{Object: skinObj, Count: 10, Price: 7}, {Object: swordObj, Count: 1, Price: 700}})
			if tt.setup != nil {
				tt.setup(r)
			}
			s.expire()
			if !maps.Equal(s.unsold, tt.want) {
				t.Errorf("unsold = %v, want %v", s.unsold, tt.want)
			}
			if !maps.Equal(s.prices, tt.wantPrices) {
				t.Errorf("prices = %v, want %v", s.prices, tt.wantPrices)
			}
			if s.awayFromTown != tt.wantAway {
				t.Errorf("awayFromTown = %v, want %v", s.awayFromTown, tt.wantAway)
			}
		})
	}
}

// TestHandedOff holds a template unsold storeUnsoldSessions sessions in a row to the NPC shop: no list or opening
// is for it, and its price is not the store's.
func TestHandedOff(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.s.unsold = map[int32]unsoldLoot{skinID: {markup: 111, sessions: storeUnsoldSessions}}
	if !r.s.handedOff(skinID) || r.s.handedOff(swordID) {
		t.Fatal("handedOff is not the third unsold session's")
	}
	if r.s.sells(skinLoot) {
		t.Error("the store sells loot it gave up")
	}
	r.s.setStep(askManage)
	r.manage(skinCand)
	if rows := r.s.storeRows(); len(rows) != 0 {
		t.Errorf("rows %v, want none for a template handed off", rows)
	}
	r.s.unsold[skinID] = unsoldLoot{markup: 111, sessions: 2}
	if rows := r.s.storeRows(); len(rows) != 1 || rows[0].Price != 5 {
		t.Errorf("rows %v, want the skin at its lowered 111 percent, 5", rows)
	}
}

// TestLowerMarkup holds the third of the way down to the NPC buy-back price.
func TestLowerMarkup(t *testing.T) {
	for _, tt := range []struct{ m, want int }{{140, 126}, {126, 117}, {117, 111}, {111, 107}, {101, 100}, {100, 100}, {90, 90}} {
		if got := lowerMarkup(tt.m); got != tt.want {
			t.Errorf("lowerMarkup(%d) = %d, want %d", tt.m, got, tt.want)
		}
	}
}
