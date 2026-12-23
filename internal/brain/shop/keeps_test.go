package shop

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
)

// TestKeepsLoadout checks what the loadout buys is never junk: the Scroll of
// Escape with no Escapes wanted (the keep set), and an Extra supply while the hook
// asks for it.
func TestKeepsLoadout(t *testing.T) {
	ore := stack(3031, 10)
	r := newRig(t, func(p *botclient.Persona) { p.Supply.Escapes = 0 })
	r.p.Supply.Extra = func(*botclient.World) map[int32]int32 { return map[int32]int32{ore.TemplateID: 500} }
	r.bag(stack(soe, 1), ore)
	for _, it := range []botclient.Item{stack(soe, 1), ore} {
		if _, ok := r.s.Junk()[it.ObjectID]; ok {
			t.Errorf("junk holds %d, want it kept", it.TemplateID)
		}
	}
	r.p.Supply.Extra = nil
	junk := r.s.Junk()
	if _, ok := junk[ore.ObjectID]; !ok {
		t.Error("no Extra supply: ore not junk")
	}
	if _, ok := junk[stack(soe, 1).ObjectID]; ok {
		t.Error("the Scroll of Escape is junk: it is the trip home")
	}
}

// TestKeepsSets checks each reason an item template is kept, and that Uses is
// Keeps but for adena, Shop.Keep and what the list keeps.
func TestKeepsSets(t *testing.T) {
	const keptByList, planned, exchange, hero = int32(6000), int32(6001), int32(6002), int32(6005)
	r := newRig(t, func(p *botclient.Persona) {
		p.Shop.Keep = []int32{hero}
		p.Potions = []int32{6010}
		p.Shots = []int32{6011}
		p.Shop.Restock = []botclient.Restock{{Item: lesser, Min: 5, Max: 20}}
		p.Recover.LiftDeathPenalty = true
	})
	r.list.Add(needs.Provider{Feature: "project", Layer: 1, Keeps: func(id int32) bool { return id == keptByList }})
	h := r.s.Hooks()
	h.PlannedDye = func(id int32) bool { return id == planned }
	h.ExchangeKeeps = func(id int32) bool { return id == exchange }
	r.bag(adena(1), wielding(bow, 0x4000))
	r.s.WantBook(6020)
	r.tm.Shadows()[6030] = true
	tests := []struct {
		name string
		id   int32
		uses bool
		keep bool
	}{
		{"adena", adenaID, false, true},
		{"Shop.Keep", hero, false, true},
		{"the list's keep", keptByList, false, true},
		{"the Scroll of Escape", soe, true, true},
		{"the planned dye", planned, true, true},
		{"the planned exchange", exchange, true, true},
		{"a resurrection scroll, no hook set", 737, true, true},
		{"the Blessed resurrection scroll", 3936, true, true},
		{"Potions", 6010, true, true},
		{"Shots", 6011, true, true},
		{"a Restock item", lesser, true, true},
		{"the arrows of the wielded bow", arrow, true, true},
		{"a wanted book", 6020, true, true},
		{"a shadow item", 6030, true, true},
		{"the Scroll: Recovery of the band", 8594, true, true},
		{"anything else", 6099, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := r.s.Uses(tt.id); got != tt.uses {
				t.Errorf("Uses = %v, want %v", got, tt.uses)
			}
			if got := r.s.Keeps(tt.id); got != tt.keep {
				t.Errorf("Keeps = %v, want %v", got, tt.keep)
			}
		})
	}
	r.p.Recover.LiftDeathPenalty = false
	if r.s.Keeps(8594) {
		t.Error("the Scroll: Recovery is kept with no death penalty to lift")
	}
}

// TestKeepsScroll checks an enchant scroll is kept for a grade the bot wears, a
// weapon scroll for the worn weapon's and an armor scroll for a worn armor piece's,
// whatever the persona names (no hook is set).
func TestKeepsScroll(t *testing.T) {
	const (
		weaponD, armorD, weaponC, armorC, blessedWeaponD, notAScroll = int32(955), int32(956), int32(951), int32(952), int32(6575), int32(6099)
	)
	tests := []struct {
		name string
		worn []botclient.Item
		keep []int32
	}{
		{"nothing worn", nil, nil},
		{"a D weapon", []botclient.Item{wielding(bowD, 0x4000)}, []int32{weaponD, blessedWeaponD}},
		{"a C chest piece", []botclient.Item{wielding(chestC, 0x400)}, []int32{armorC}},
		{"both", []botclient.Item{wielding(bowD, 0x4000), wielding(chestC, 0x400)}, []int32{weaponD, blessedWeaponD, armorC}},
		{"no grade worn", []botclient.Item{wielding(bow, 0x4000)}, nil},
		{"a D bow carried, not worn", []botclient.Item{stack(bowD, 1)}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.bag(tt.worn...)
			for _, id := range []int32{weaponD, armorD, weaponC, armorC, blessedWeaponD, notAScroll} {
				if got, want := r.s.Uses(id), slices.Contains(tt.keep, id); got != want {
					t.Errorf("Uses(%d) = %v, want %v", id, got, want)
				}
			}
		})
	}
	r := newRig(t, nil)
	r.s.d.Travel = nil
	r.bag(wielding(bowD, 0x4000))
	if r.s.Uses(weaponD) {
		t.Error("no travel map: an enchant scroll is kept")
	}
}

// TestKeepsBuffPotionAndSupplies checks the build's buff potion and the use
// meter's supplies are kept.
func TestKeepsBuffPotionAndSupplies(t *testing.T) {
	r := newRig(t, nil)
	r.kit.Gear.BuffPotion = 6040
	r.bag(adena(1))
	if !r.s.Uses(6040) || r.s.Uses(6041) {
		t.Errorf("Uses(buff potion) = %v, Uses(other) = %v, want true and false", r.s.Uses(6040), r.s.Uses(6041))
	}
}

// TestKeepHook checks that what the persona's keep hook keeps is no junk, and the
// stack it keeps is kept as an item, not as a template.
func TestKeepHook(t *testing.T) {
	kept, other := botclient.Item{ObjectID: 110, TemplateID: 6050, Count: 1}, botclient.Item{ObjectID: 111, TemplateID: 6050, Count: 1}
	r := newRig(t, nil)
	r.bag(adena(1), kept, other)
	if len(r.s.Junk()) != 2 {
		t.Fatalf("without a hook: junk %v, want both", r.s.Junk())
	}
	r.p.Holds = func(_ *botclient.World, it botclient.Item) botclient.Hold {
		return botclient.Hold{Keep: it.ObjectID == kept.ObjectID}
	}
	junk := r.s.Junk()
	if _, ok := junk[kept.ObjectID]; ok || len(junk) != 1 {
		t.Errorf("junk = %v, want only the stack the hook leaves", junk)
	}
	if !r.s.KeepsItem(kept) || r.s.KeepsItem(other) {
		t.Errorf("KeepsItem = %v and %v, want the hook's stack only", r.s.KeepsItem(kept), r.s.KeepsItem(other))
	}
}

// TestJunkRules checks what is never junk: equipped items, quest items, augmented
// ones, a piece worn next, a weapon fallen back to, a piece of the set, a valuable
// and a template a sell window left out.
func TestJunkRules(t *testing.T) {
	plain := botclient.Item{ObjectID: 200, TemplateID: 6100, Count: 1}
	mod := func(f func(*botclient.Item)) botclient.Item { it := plain; f(&it); return it }
	tests := []struct {
		name string
		it   botclient.Item
		set  func(h *Hooks)
		junk bool
	}{
		{name: "plain", it: plain, junk: true},
		{name: "equipped", it: mod(func(it *botclient.Item) { it.Equipped = true })},
		{name: "quest", it: mod(func(it *botclient.Item) { it.SubCategory = 3 })},
		{name: "augmented", it: mod(func(it *botclient.Item) { it.Augmentation = 7 })},
		{name: "worn next", it: plain, set: func(h *Hooks) { h.WearsNext = func(botclient.Item) bool { return true } }},
		{name: "falls back", it: plain, set: func(h *Hooks) { h.FallsBack = func(botclient.Item) bool { return true } }},
		{name: "of the set", it: plain, set: func(h *Hooks) { h.KeepsForSet = func(botclient.Item) bool { return true } }},
		{name: "valuable", it: plain, set: func(h *Hooks) { h.Valuable = func(botclient.Item) bool { return true } }},
		{name: "the hooks say no", it: plain, junk: true, set: func(h *Hooks) {
			no := func(botclient.Item) bool { return false }
			h.WearsNext, h.FallsBack, h.KeepsForSet, h.Valuable = no, no, no, no
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			if tt.set != nil {
				tt.set(r.s.Hooks())
			}
			r.bag(tt.it)
			if _, ok := r.s.Junk()[tt.it.ObjectID]; ok != tt.junk {
				t.Errorf("junk = %v, want %v", ok, tt.junk)
			}
		})
	}
	r := newRig(t, nil)
	r.bag(plain)
	r.s.MarkUnsellable(map[int32]botclient.Item{plain.ObjectID: plain})
	if len(r.s.Junk()) != 0 {
		t.Error("a template a sell window left out is junk")
	}
}

// TestSellRows checks the sale: every junk stack the window lists, whole, and the
// junk it leaves out is junk no more, unless the request is full.
func TestSellRows(t *testing.T) {
	a, b := botclient.Item{ObjectID: 201, TemplateID: 6101, Count: 5}, botclient.Item{ObjectID: 202, TemplateID: 6102, Count: 1}
	kept := botclient.Item{ObjectID: 203, TemplateID: soe, Count: 9}
	r := newRig(t, nil)
	r.bag(adena(1), a, b, kept)
	got := r.s.SellRows(botwire.SellList{Items: []botwire.ShopItem{
		{ObjectID: 201, TemplateID: 6101, Count: 3}, {ObjectID: 203, TemplateID: soe, Count: 9},
	}})
	if want := []botwire.SellRow{{Object: 201, Item: 6101, Count: 3}}; !slices.Equal(got, want) {
		t.Errorf("SellRows = %v, want %v: the listed junk stack, as the window counts it", got, want)
	}
	if _, ok := r.s.Junk()[b.ObjectID]; ok {
		t.Error("the stack the window left out is still junk")
	}
	if _, ok := r.s.Junk()[a.ObjectID]; !ok {
		t.Error("the stack sold left the junk")
	}
}

// TestBooks checks the spellbooks wanted by a trainer: bought, they are held and
// never junk until a learn uses them.
func TestBooks(t *testing.T) {
	const book = int32(8000)
	r := newRig(t, nil)
	r.bag(adena(1))
	if r.s.BooksArrived() {
		t.Error("books arrived with none wanted")
	}
	r.s.WantBook(book)
	if !r.s.Uses(book) {
		t.Error("a wanted book is not kept")
	}
	if r.s.BooksArrived() {
		t.Error("books arrived with none carried")
	}
	r.bag(adena(1), stack(book, 1))
	if !r.s.BooksArrived() {
		t.Fatal("the carried book did not arrive")
	}
	if r.s.BooksArrived() {
		t.Error("the book arrived twice")
	}
	if !r.s.Uses(book) {
		t.Error("a held book is not kept")
	}
	if _, ok := r.s.Junk()[stack(book, 1).ObjectID]; ok {
		t.Error("a held book is junk")
	}
	if got := r.s.Wants(false); slices.ContainsFunc(got, func(w needs.Want) bool { return w.Item == book }) {
		t.Errorf("a carried book is still wanted: %v", got)
	}
	r.bag(adena(1))
	r.s.BooksArrived()
	if r.s.Uses(book) {
		t.Error("a book a learn used is held still")
	}
}
