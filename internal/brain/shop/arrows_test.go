package shop

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
)

// TestBowArrows checks the arrow the wielded bow shoots: the arrow of its crystal
// grade, none for another weapon, a carried bow or no weapon.
func TestBowArrows(t *testing.T) {
	tests := []struct {
		name  string
		items []botclient.Item
		want  int32
	}{
		{name: "no weapon"},
		{name: "no grade bow", items: []botclient.Item{wielding(bow, 0x4000)}, want: arrow},
		{name: "D grade bow", items: []botclient.Item{wielding(bowD, 0x4000)}, want: arrowD},
		{name: "a sword", items: []botclient.Item{wielding(shortSword, 0x80)}},
		{name: "a bow carried, not wielded", items: []botclient.Item{{ObjectID: 9, TemplateID: bow, Count: 1}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.bag(tt.items...)
			if got := r.s.BowArrows(); got != tt.want {
				t.Errorf("BowArrows = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestNextBowArrows checks the arrows of the bow the gear errand wears next: a
// shadow weapon goes before a permanent one, and none is none.
func TestNextBowArrows(t *testing.T) {
	r := newRig(t, nil)
	r.bag(adena(1))
	if got := r.s.NextBowArrows(); got != 0 {
		t.Errorf("no gear: NextBowArrows = %d, want 0", got)
	}
	permanent := botclient.Item{ObjectID: 7, TemplateID: bowD, Count: 1}
	shadow := botclient.Item{ObjectID: 8, TemplateID: bow, Count: 1}
	r.s.Hooks().NextWeapon = func() botclient.Item { return permanent }
	if got := r.s.NextBowArrows(); got != arrowD {
		t.Errorf("NextBowArrows = %d, want %d", got, arrowD)
	}
	if got := r.s.NextWeapon(); got != permanent {
		t.Errorf("NextWeapon = %v, want the hook's", got)
	}
	r.s.Hooks().ShadowNext = func() botclient.Item { return shadow }
	if got := r.s.NextBowArrows(); got != arrow {
		t.Errorf("a shadow bow: NextBowArrows = %d, want %d", got, arrow)
	}
	r.s.Hooks().ShadowNext = func() botclient.Item { return botclient.Item{} }
	r.s.Hooks().NextWeapon = func() botclient.Item { return botclient.Item{ObjectID: 9, TemplateID: shortSword, Count: 1} }
	if got := r.s.NextBowArrows(); got != 0 {
		t.Errorf("a sword next: NextBowArrows = %d, want 0", got)
	}
}

// TestArrowWants checks the purchase: the arrows of the wielded bow and of the
// next one, each up to ArrowsMax once fewer than ArrowsMin are carried, the same
// arrows once, none with a zero ArrowsMax or enough carried.
func TestArrowWants(t *testing.T) {
	wield := []botclient.Item{wielding(bow, 0x4000)}
	nextD := &botclient.Item{ObjectID: 7, TemplateID: bowD, Count: 1}
	nextSame := &botclient.Item{ObjectID: 7, TemplateID: bow, Count: 1}
	tests := []struct {
		name  string
		items []botclient.Item
		next  *botclient.Item
		edit  func(p *botclient.Persona)
		want  []needs.Row
	}{
		{name: "none wielded"},
		{name: "wielded, none carried", items: wield, want: []needs.Row{{Item: arrow, Count: 1000}}},
		{name: "wielded, some carried", items: append(slices.Clone(wield), stack(arrow, 150)), want: []needs.Row{{Item: arrow, Count: 850}}},
		{name: "wielded, enough", items: append(slices.Clone(wield), stack(arrow, 200))},
		{name: "ArrowsMax 0", items: wield, edit: func(p *botclient.Persona) { p.Shop.ArrowsMax = 0 }},
		{name: "the next bow too", items: wield, next: nextD, want: []needs.Row{{Item: arrow, Count: 1000}, {Item: arrowD, Count: 1000}}},
		{name: "the next bow of the same arrows", items: wield, next: nextSame, want: []needs.Row{{Item: arrow, Count: 1000}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.edit)
			r.bag(tt.items...)
			if tt.next != nil {
				r.s.Hooks().NextWeapon = func() botclient.Item { return *tt.next }
			}
			if got := r.s.ArrowWants(); !slices.Equal(got, tt.want) {
				t.Errorf("ArrowWants = %v, want %v", got, tt.want)
			}
		})
	}
	r := newRig(t, nil)
	r.bag(adena(1))
	if row, ok := r.s.ArrowRow(0); ok {
		t.Errorf("ArrowRow(0) = %v, want none", row)
	}
	if row, ok := r.s.ArrowRow(arrow); !ok || row != (needs.Row{Item: arrow, Count: 1000}) {
		t.Errorf("ArrowRow = %v %v, want 1000 arrows", row, ok)
	}
}

// TestKeepsArrows checks the arrows of the wielded bow and of the one worn next
// are never junk, and nothing else of the kind is kept for them.
func TestKeepsArrows(t *testing.T) {
	r := newRig(t, nil)
	r.bag(adena(1), wielding(bow, 0x4000), stack(arrow, 5), stack(arrowD, 5))
	junk := r.s.Junk()
	if _, ok := junk[stack(arrow, 5).ObjectID]; ok {
		t.Error("the wielded bow's arrows are junk")
	}
	if _, ok := junk[stack(arrowD, 5).ObjectID]; !ok {
		t.Error("the arrows of no bow of the bot's are kept")
	}
	r.s.Hooks().NextWeapon = func() botclient.Item { return botclient.Item{ObjectID: 7, TemplateID: bowD, Count: 1} }
	if _, ok := r.s.Junk()[stack(arrowD, 5).ObjectID]; ok {
		t.Error("the arrows of the bow worn next are junk")
	}
}
