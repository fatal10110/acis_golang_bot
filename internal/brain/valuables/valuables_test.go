package valuables

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestValuable holds the valuable test (docs/valuables/score.md "Valuable test", D31): the numeric
// test of the policy, then what the bot keeps, wears or cannot sell.
func TestValuable(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig)
		it    botclient.Item
		want  bool
	}{
		{name: "a priced item over the floor", it: item(swordObj, sword), want: true},
		{name: "an item under the price floor", it: item(wandObj, trinket)},
		{name: "an item with no price", it: item(wandObj, 9999)},
		{name: "equipped", it: botclient.Item{ObjectID: swordObj, TemplateID: sword, Count: 1, Equipped: true}},
		{name: "a quest item", it: botclient.Item{ObjectID: swordObj, TemplateID: sword, Count: 1, SubCategory: botclient.SubCategoryQuest}},
		{name: "augmented", it: botclient.Item{ObjectID: swordObj, TemplateID: sword, Count: 1, Augmentation: 5}},
		{name: "kept for the bot's use", setup: func(r *rig) { r.keeps[sword] = true }, it: item(swordObj, sword)},
		{name: "kept by the persona's hook", setup: func(r *rig) { r.hold[sword] = botclient.Hold{Keep: true} }, it: item(swordObj, sword)},
		{name: "worn next by the gear errand", setup: func(r *rig) { r.wears[sword] = true }, it: item(swordObj, sword)},
		{name: "the policy disabled", setup: func(r *rig) { r.persona.Valuables.Enabled = false }, it: item(swordObj, sword)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			if tt.setup != nil {
				tt.setup(r)
			}
			if got := r.v.Valuable(tt.it); got != tt.want {
				t.Errorf("Valuable = %v, want %v", got, tt.want)
			}
		})
	}
	t.Run("the gear part is left out of the unworn test", func(t *testing.T) {
		r := newRig(t)
		r.wears[sword] = true
		if r.v.Valuable(item(swordObj, sword)) || !r.v.ValuableUnworn(item(swordObj, sword)) {
			t.Error("a worn-next sword: Valuable true or ValuableUnworn false, want false and true")
		}
	})
	t.Run("a shadow item, a dye and a shop's ware are none", func(t *testing.T) {
		r := newRig(t)
		m := r.cfg.Travel
		m.Shadows()[sword], m.Dyes()[wand] = true, true
		m.Cheapest()[trinket] = 1
		for _, id := range []int32{sword, wand, trinket} {
			if r.v.Valuable(item(swordObj, id)) {
				t.Errorf("template %d is a valuable", id)
			}
		}
	})
}

// TestSync derives the ledger from what the bot carries: an entry at its first ask, the units
// carried, the held gauge, and the rows the Bot keeps across restarts, by template and enchant.
func TestSync(t *testing.T) {
	r := newRig(t, item(swordObj, sword), item(swordObj2, sword), item(wandObj, wand), item(0x30000009, trinket))
	r.v.Sync(t0)
	if rows := r.v.Ledger(); len(rows) != 2 || rows[0].Template != sword || rows[0].Ask != 136000 || rows[1].Template != wand || rows[1].Ask != 120000 {
		t.Fatalf("ledger %+v, want the sword at 136000 and the wand at 120000, the trinket none", rows)
	}
	e := r.book.Entry(swordKey())
	if e == nil || e.Carried() != 2 || e.Stored() != 0 || e.Released() {
		t.Fatalf("the sword's entry %+v, want two carried", e)
	}
	held := r.v.Held()
	if len(held) != 2 || held[0].TemplateID != sword || held[0].Carried != 2 || held[0].Ask != 136000 || held[1].TemplateID != wand {
		t.Errorf("held %+v, want the sword's two carried and the wand", held)
	}
	snap := r.reg.Collect(t0)
	if got := snap.ValuablesHeld; got != 3 {
		t.Errorf("held gauge %d, want 3", got)
	}
	// The bot sells the swords: the entries of units none left are dropped once the private
	// status is known (it is not: the stored accessor reports it unknown, so they stay).
	r.world.Apply(botclient.ItemList{}, t0)
	r.v.Sync(at(1))
	if len(r.v.Ledger()) != 2 {
		t.Errorf("ledger %+v: an entry with no unit is kept while the private status is unknown", r.v.Ledger())
	}
	off := newRig(t, item(swordObj, sword))
	off.persona.Valuables.Enabled = false
	off.v.Sync(t0)
	if off.v.Ledger() != nil || off.v.Held() != nil {
		t.Error("the policy disabled still keeps a ledger")
	}
}

// TestFirstAskAndFloor holds the prices (docs/valuables/whispers.md "Prices", D32): the reference
// price at the policy's percent, never under the floor, which the store's price lifts.
func TestFirstAskAndFloor(t *testing.T) {
	r := newRig(t)
	if got := r.v.Floor(swordKey()); got != 136000 {
		t.Errorf("floor %d, want the worth 136000", got)
	}
	r.persona.Valuables.FloorPct = 10
	r.v.Hooks().StorePrice = func(ref int32) int32 { return ref / 2 }
	if got := r.v.Floor(swordKey()); got != 68000 {
		t.Errorf("floor %d, want the store's price 68000 over 10 percent of the worth", got)
	}
	if got := r.v.firstAsk(swordKey()); got != 136000 {
		t.Errorf("first ask %d, want the reference price at 100 percent", got)
	}
	if !r.v.armed() || r.v.Floor(botclient.NewValuableKey(sword, 0)) == 0 {
		t.Error("the floor is none for a priced template")
	}
}

// TestFees holds the deposit fees the merchant's shop visits never spend: a row's fee for the larger
// of the policy's HoldRows and the carried rows; the carried released ones once the budget is spent.
func TestFees(t *testing.T) {
	r := newRig(t, item(swordObj, sword))
	if got, want := r.v.Fees(), int64(30*r.persona.Valuables.HoldRows); got != want {
		t.Errorf("fees %d, want %d (HoldRows rows)", got, want)
	}
	r.persona.Valuables.HoldRows = 0
	if got := r.v.Fees(); got != 30 {
		t.Errorf("fees %d, want 30 (one carried row)", got)
	}
	r.persona.Valuables.Enabled = false
	if got := r.v.Fees(); got != 0 {
		t.Errorf("fees %d with the policy disabled, want 0", got)
	}
}

// TestNoPrivateShared holds the keeper marks to the Bot's map: a mark the warehouse errand makes is
// in it, so it survives the session.
func TestNoPrivateShared(t *testing.T) {
	r := newRig(t)
	r.wh.MarkNoPrivate(rolfeTp)
	if !r.book.NoPrivate()[rolfeTp] {
		t.Error("the errand's mark is not in the Bot's map")
	}
	if !slices.Contains([]int32{rolfeTp}, rolfeTp) || !r.wh.NoPrivate(rolfeTp) {
		t.Error("the errand lost its mark")
	}
}
