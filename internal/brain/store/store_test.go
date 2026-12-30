package store

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestRuleOpensAndCloses is a seated merchant's store of its loot, from the stand-up to the sale that emptied it.
func TestRuleOpensAndCloses(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot, arrowsLoot, swordLoot, threadLoot)
	r.w.Self.Sitting = true
	r.stoodAt = at(-time.Hour)
	steps := []struct {
		name string
		at   time.Duration
		pre  func()
		want botclient.ActionKind
		// wantPayload is the frame's payload, nil to skip the check.
		wantPayload []byte
		wantDecided bool
	}{
		{name: "stand up", at: time.Second, want: botclient.ActSitStand, wantDecided: true},
		{name: "wait for the stand to end", at: 2 * time.Second, pre: func() { r.w.Self.Sitting, r.stoodAt = false, at(2*time.Second) }, wantDecided: true},
		{name: "open", at: 5 * time.Second, want: botclient.ActStoreManage, wantPayload: botwire.EncodeRequestPrivateStoreManageSell(), wantDecided: true},
		{name: "wait for the manage list", at: 6 * time.Second, wantDecided: true},
		{name: "title", at: 7 * time.Second, pre: func() { r.manage(skinCand, arrowsCand, swordCand, threadCand) }, want: botclient.ActStoreTitle, wantPayload: botwire.EncodeSetPrivateStoreMsgSell("Loot for sale"), wantDecided: true},
		{
			// The skin at 7 (1.4 times 5) and the sword at 700; never the arrows an NPC sells, nor the thread,
			// worth nothing to an NPC.
			name: "list", at: 8 * time.Second, want: botclient.ActStoreList, wantDecided: true,
			wantPayload: botwire.EncodeSetPrivateStoreListSell(false, []Row{{Object: skinObj, Count: 10, Price: 7}, {Object: swordObj, Count: 1, Price: 700}}),
		},
		{name: "wait for the store", at: 9 * time.Second, wantDecided: true},
		{name: "open for business", at: 10 * time.Second, pre: func() { r.w.Self.StoreType = typeSell }, wantDecided: true},
		{
			name: "sold out", at: time.Minute, wantDecided: true,
			pre: func() {
				r.w.Self.StoreType = 0
				r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
					{State: botclient.ItemModified, Item: adena(1770)}, {State: botclient.ItemRemoved, Item: skinLoot}, {State: botclient.ItemRemoved, Item: swordLoot},
				}}, at(time.Minute))
			},
		},
		// The arrows and the thread are no loot to sell: back to play.
		{name: "closed", at: time.Minute + time.Second},
	}
	for _, tt := range steps {
		if tt.pre != nil {
			tt.pre()
		}
		a, ok := r.decide(at(tt.at))
		if ok != tt.wantDecided || a.Kind() != tt.want || tt.wantPayload != nil && !reflect.DeepEqual(a.Payload(), tt.wantPayload) {
			t.Fatalf("%s: wrote %v %v %x, want %v %v %x", tt.name, a.Kind(), ok, a.Payload(), tt.want, tt.wantDecided, tt.wantPayload)
		}
	}
	s := r.s
	if s.Active() || s.claimed || r.cfg.Stores.Open() != 0 || s.sold != 770 || !s.nextAt.Equal(at(time.Minute+5*time.Minute)) {
		t.Errorf("store %+v, registry %d open, want it ended, released, 770 sold and the next opening Retry away", *s, r.cfg.Stores.Open())
	}
	if p, ok := s.Price(skinID); !ok || p != 7 {
		t.Errorf("Price(skin) = %d, %v, want the store's 7", p, ok)
	}
	if _, ok := s.Price(arrowID); ok {
		t.Error("Price(arrows) priced, want an NPC shop's item unpriced")
	}
}

// TestFactTracksTheSteps holds the store's fact to the steps: active from the opening's request to the end.
func TestFactTracksTheSteps(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	f := r.s.Fact()
	if f.Active || r.s.Active() {
		t.Fatal("a store not started is active")
	}
	r.stoodAt = at(-time.Hour)
	r.decide(at(time.Second))
	if !f.Active || !r.s.Active() {
		t.Fatalf("after the request: fact %v, active %v, want both", f.Active, r.s.Active())
	}
	r.s.EndSession()
	r.decide(at(2 * time.Second))
	if f.Active || r.s.Active() {
		t.Fatalf("after the quit: fact %v, active %v, want neither", f.Active, r.s.Active())
	}
}

// TestRowsBudget checks that a store lists no more than the budget left.
func TestRowsBudget(t *testing.T) {
	tests := []struct {
		name         string
		budget, sold int64
		want         []Row
	}{
		{name: "all", budget: 1000, want: []Row{{Object: skinObj, Count: 10, Price: 7}, {Object: swordObj, Count: 1, Price: 700}}},
		{name: "the sword past the budget left", budget: 1000, sold: 900, want: []Row{{Object: skinObj, Count: 10, Price: 7}}},
		{name: "part of the stack", budget: 50, want: []Row{{Object: skinObj, Count: 7, Price: 7}}},
		{name: "nothing left", budget: 50, sold: 50},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.budget, adena(1000), skinLoot, swordLoot)
			r.s.sold = tt.sold
			r.s.setStep(askManage)
			r.manage(skinCand, swordCand)
			if got := r.s.storeRows(); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("storeRows = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestRowsCaps checks the row cap and the adena cap of the server's FillSell.
func TestRowsCaps(t *testing.T) {
	for _, tt := range []struct {
		name string
		room int64
		want []Row
	}{
		{"both fit", 770, []Row{{Object: skinObj, Count: 10, Price: 7}, {Object: swordObj, Count: 1, Price: 700}}},
		{"the sword does not fit after the skins", 700, []Row{{Object: skinObj, Count: 10, Price: 7}}},
		{"part of the skins", 30, []Row{{Object: skinObj, Count: 4, Price: 7}}},
	} {
		r := newRig(t, 1<<40, adena(int32(1<<31-1-tt.room)), skinLoot, swordLoot)
		r.s.setStep(askManage)
		r.manage(skinCand, swordCand)
		if got := r.s.storeRows(); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: rows = %v, want %v", tt.name, got, tt.want)
		}
	}
	r := newRig(t, 1<<40, adena(1000), skinLoot, swordLoot)
	r.cfg.Persona.Store.MaxRows = 1
	r.s.setStep(askManage)
	r.manage(skinCand, swordCand)
	if got := r.s.storeRows(); len(got) != 1 || got[0].Object != skinObj {
		t.Errorf("rows with MaxRows 1 = %v, want the first candidate only", got)
	}
}

// TestRowsAreLoot holds what the store sells: no equipped, quest, augmented or kept item, nothing with no travel
// map, and the gear's and the valuables' answers.
func TestRowsAreLoot(t *testing.T) {
	tests := []struct {
		name  string
		item  botclient.Item
		setup func(*rig)
		want  bool
	}{
		{name: "loot", item: skinLoot, want: true},
		{name: "an NPC shop's item", item: arrowsLoot},
		{name: "equipped", item: botclient.Item{ObjectID: 1, TemplateID: skinID, Count: 1, Equipped: true}},
		{name: "a quest item", item: botclient.Item{ObjectID: 1, TemplateID: skinID, Count: 1, SubCategory: botclient.SubCategoryQuest}},
		{name: "augmented", item: botclient.Item{ObjectID: 1, TemplateID: skinID, Count: 1, Augmentation: 5}},
		{name: "no travel map", item: skinLoot, setup: func(r *rig) { r.cfg.Travel = nil }},
		{name: "worn next", item: skinLoot, setup: func(r *rig) { r.s.d.WearsNext = func(botclient.Item) bool { return true } }},
		{name: "kept for a set", item: skinLoot, setup: func(r *rig) { r.s.d.KeepsForSet = func(botclient.Item) bool { return true } }},
		{name: "a valuable", item: skinLoot, setup: func(r *rig) { r.s.Hooks().Valuable = func(botclient.Item) bool { return true } }},
		{name: "fallen back to", item: skinLoot, setup: func(r *rig) { r.s.d.FallsBack = func(botclient.Item) bool { return true } }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, 1000, adena(1000))
			if tt.setup != nil {
				tt.setup(r)
			}
			if got := r.s.Loot(tt.item); got != tt.want {
				t.Errorf("Loot = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestMarkupPrice holds the price to the NPC buy-back price and the reference price above it.
func TestMarkupPrice(t *testing.T) {
	for _, tt := range []struct {
		ref    int32
		markup int
		want   int32
	}{{10, 140, 7}, {1000, 140, 700}, {1, 140, 0}, {2, 200, 0}, {1000, 200, 0}, {1000, 199, 995}} {
		if got := markupPrice(tt.ref, tt.markup); got != tt.want {
			t.Errorf("markupPrice(%d, %d) = %d, want %d", tt.ref, tt.markup, got, tt.want)
		}
	}
}

// TestSessionMarkupDrawn draws the markup once from the persona's range, the lowest without a generator.
func TestSessionMarkupDrawn(t *testing.T) {
	r := newRig(t, 1000, adena(1000))
	r.cfg.Persona.Store.MinMarkup, r.cfg.Persona.Store.MaxMarkup = 120, 150
	got := r.s.LootPrice(swordID, 1000)
	if got < 600 || got > 750 || r.s.markup < 120 || r.s.markup > 150 {
		t.Fatalf("price %d at markup %d, want one within 120 to 150 percent", got, r.s.markup)
	}
	if again := r.s.LootPrice(swordID, 1000); again != got {
		t.Errorf("the second price %d differs from the first %d: the markup is drawn once", again, got)
	}
	r.s.d.Rand, r.s.markup = nil, 0
	if got := r.s.LootPrice(swordID, 1000); got != 600 {
		t.Errorf("price with no generator %d, want the lowest markup's 600", got)
	}
}

// TestTitleFits holds the title to the server's 29 UTF-16 units.
func TestTitleFits(t *testing.T) {
	for _, tt := range []struct {
		title string
		want  bool
	}{{"Loot for sale", true}, {"12345678901234567890123456789", true}, {"123456789012345678901234567890", false}, {"😀😀😀😀😀😀😀😀😀😀😀😀😀😀😀", false}, {"😀😀😀😀😀😀😀😀😀😀😀😀😀😀", true}} {
		if got := TitleFits(tt.title); got != tt.want {
			t.Errorf("TitleFits(%q) = %v, want %v", tt.title, got, tt.want)
		}
	}
	// A title the server would drop is not sent: the opening goes on to the list.
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.cfg.Persona.Store.Title = "123456789012345678901234567890"
	r.stoodAt = at(-time.Hour)
	r.decide(at(time.Second))
	r.manage(skinCand)
	if a, _ := r.decide(at(2 * time.Second)); a.Kind() != botclient.ActStoreList {
		t.Errorf("a too long title wrote %v, want the list", a.Kind())
	}
}
