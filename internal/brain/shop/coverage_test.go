package shop

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
)

// TestBuyRowsJumpGoal checks the grade jump's pieces replace the gear goal while
// the jump plans (Hooks.JumpGoal): comfort is skipped for the goal in reach, and a
// jump that plans nothing leaves the gear goal as it is.
func TestBuyRowsJumpGoal(t *testing.T) {
	const far, money = int32(9999), 10000 + 130000
	price := map[int32]int64{falchion: 244000, far: 1 << 40}
	tests := []struct {
		name       string
		goal, jump []int32
		want       []botwire.BuyRow
	}{
		{name: "the goal in reach saves", goal: []int32{falchion}},
		{name: "the jump out of reach does not", goal: []int32{falchion}, jump: []int32{far}, want: []botwire.BuyRow{row(soe, 1)}},
		{name: "the jump in reach saves over a goal out of it", goal: []int32{far}, jump: []int32{falchion}},
		{name: "no jump leaves the goal", goal: []int32{far}, want: []botwire.BuyRow{row(soe, 1)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.bag(adena(money), stack(soe, 1))
			h := r.s.Hooks()
			h.GearGoal = func() ([]int32, []int32) { return tt.goal, nil }
			h.JumpGoal = func() []int32 { return tt.jump }
			h.Spend = func(ids []int32) int64 {
				var sum int64
				for _, id := range ids {
					sum += price[id]
				}
				return sum
			}
			if got := r.s.BuyRows(window(money, sells(soe, soePrice))); !slices.Equal(got, tt.want) {
				t.Errorf("BuyRows = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestWantsComfortRows checks the comfort tier: the shop's own rows (the supplies
// topped up, the build's buff potion) and then the list's comfort rows, only when
// asked.
func TestWantsComfortRows(t *testing.T) {
	r := newRig(t, func(p *botclient.Persona) { p.Supply.TripMinutes = 60 })
	r.kit.Gear.BuffPotion = alacrity
	r.bag(adena(100000), stack(soe, 1))
	r.provider("project", 12, want(needs.TierProject, scroll, 1))
	r.provider("dyes", 11, want(needs.TierComfort, dye, 2))
	r.p.Shop.Comfort = true
	// One of two Scrolls of Escape is over Refill percent: no supplies row, only
	// comfort tops it up.
	var supplies []int32
	comfort := []int32{soe, alacrity, dye}
	if got := ids(r.s.Wants(false)); !slices.Equal(got, append(slices.Clone(supplies), scroll)) {
		t.Errorf("Wants(false) = %v, want the project alone", got)
	}
	got := r.s.Wants(true)
	if want := append(append(slices.Clone(supplies), scroll), comfort...); !slices.Equal(ids(got), want) {
		t.Fatalf("Wants(true) = %v, want items %v", got, want)
	}
	// 60 minutes of a 20-minute effect; the list's row keeps its feature.
	if n := len(got); got[n-2].Count != 3 || got[n-2].Tier != needs.TierComfort || got[n-1].Feature != "dyes" || got[n-1].Count != 2 {
		t.Errorf("comfort rows = %v, want the potion x3 then the dyes x2", got[n-2:])
	}
	r.p.Shop.Comfort = false
	if got := ids(r.s.Wants(true)); !slices.Equal(got, append(slices.Clone(supplies), scroll)) {
		t.Errorf("Comfort off: Wants(true) = %v, want no comfort rows", got)
	}
}

// TestWantsSuppliesOrder pins the supplies tier's order: the Scroll: Recovery
// first (#491), then the books, the Restock rows, the shots, the use meter's, the
// arrows, the reagents and the Extra supplies, and the list's riders last.
func TestWantsSuppliesOrder(t *testing.T) {
	const book, extra = int32(8000), int32(1831)
	r := newRig(t, func(p *botclient.Persona) {
		p.Recover.LiftDeathPenalty = true
		p.Shop.Restock = []botclient.Restock{{Item: lesser, Min: 5, Max: 20}}
		p.Supply.Extra = func(*botclient.World) map[int32]int32 { return map[int32]int32{extra: 7} }
	})
	r.kit.Heals = []botclient.Heal{{Skill: skillHeal}}
	r.know(skillHeal)
	r.bag(adena(100000), wielding(bow, 0x4000))
	r.w.Self.DeathPenalty = 2
	r.s.WantBook(book)
	r.provider("party", 9, needs.Want{Row: needs.Row{Item: 737, Count: 2}, Tier: needs.TierSupplies, Rider: true})
	want := []int32{recovery, book, lesser, soe, arrow, spiritOre, extra, 737}
	got := r.s.Wants(false)
	if !slices.Equal(ids(got), want) {
		t.Fatalf("Wants = %v, want items %v", got, want)
	}
	if got[0].Count != 2 {
		t.Errorf("Scroll: Recovery x%d, want one per death penalty level", got[0].Count)
	}
}

// TestUsesShotKept checks a shot the shots package keeps (one the wielded weapon
// charges) is no junk although no trip target, Restock row or Persona.Shots names
// it, and is sold once no weapon charges it.
func TestUsesShotKept(t *testing.T) {
	r := newRig(t, nil)
	r.bag(adena(1), wielding(shortSword, 0x80), stack(soulshot, 10))
	if !r.s.Uses(soulshot) {
		t.Error("the shot the wielded weapon charges is junk")
	}
	if _, ok := r.s.Junk()[stack(soulshot, 10).ObjectID]; ok {
		t.Error("junk holds the usable shot")
	}
	r.bag(adena(1), stack(soulshot, 10))
	if r.s.Uses(soulshot) {
		t.Error("no weapon charges it: the shot is kept")
	}
}

// TestSlotOf checks the gear slot of each body part mask, which decides the one
// piece per slot a visit buys.
func TestSlotOf(t *testing.T) {
	tests := []struct {
		part int32
		want gearSlot
	}{
		{0x0080, slotWeapon},
		{0x4000, slotWeapon},
		{0x0100, slotShield},
		{0x0400, slotBody},
		{0x8000, slotBody},
		{0x0800, slotLegs},
		{0x0040, slotHead},
		{0x0200, slotGloves},
		{0x1000, slotFeet},
		{0x0008, slotNeck},
		{0x0002, slotEar},
		{0x0004, slotEar},
		{0x0006, slotEar},
		{0x0010, slotFinger},
		{0x0020, slotFinger},
		{0x0030, slotFinger},
		{0, slotNone},
		{0x0001, slotNone},
		{0x2000, slotNone},
		{0x0300, slotNone},
	}
	for _, tt := range tests {
		if got := slotOf(tt.part); got != tt.want {
			t.Errorf("slotOf(%#x) = %d, want %d", tt.part, got, tt.want)
		}
	}
}

// TestSellRowsFull checks a request stops at the server's row cap: the stacks past
// it stay junk, and the ones the window left out are junk no more only when the
// request has room.
func TestSellRowsFull(t *testing.T) {
	var items []botclient.Item
	var listed []botwire.ShopItem
	for i := range int32(maxRows + 5) {
		it := botclient.Item{ObjectID: 300 + i, TemplateID: 7000 + i, Count: 1}
		items = append(items, it)
		listed = append(listed, botwire.ShopItem{ObjectID: it.ObjectID, TemplateID: it.TemplateID, Count: 1})
	}
	unlisted := botclient.Item{ObjectID: 900, TemplateID: 7900, Count: 1}
	r := newRig(t, nil)
	r.bag(append(items, unlisted, adena(1))...)
	if got := r.s.SellRows(botwire.SellList{Items: listed}); len(got) != maxRows {
		t.Fatalf("SellRows has %d rows, want the cap %d", len(got), maxRows)
	}
	junk := r.s.Junk()
	if _, ok := junk[items[maxRows].ObjectID]; !ok {
		t.Error("a stack past the cap is no junk: it waits for the next request")
	}
	if _, ok := junk[unlisted.ObjectID]; !ok {
		t.Error("a full request marked the stack the window left out: it may only have missed the cap")
	}
}
