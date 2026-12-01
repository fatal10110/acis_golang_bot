package botclient

import (
	"maps"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// shadowBow is a C-grade shadow bow (the Elemental Bow's shadow row of
// list 319463001), shooting the C-grade arrows.
const shadowBow int32 = 8835

// newShadowArcher is newShadowBrain's level 42 bot as a Hawkeye, the list
// also making the shadow bow, the travel map knowing the C-grade arrows.
func newShadowArcher(t *testing.T, items ...Item) *Brain {
	t.Helper()
	b := newShadowBrain(t, items...)
	b.world.Self.ClassID = classHawkeye
	m := b.cfg.Travel
	all := maps.Clone(gearTemplates)
	maps.Copy(all, shadowTemplates)
	maps.Copy(all, map[int32]datapack.Item{
		shadowBow:      {ID: shadowBow, Type: "Weapon", BodyPart: "lrhand", Kind: "BOW", Grade: 2, Duration: 300, Stats: datapack.Stats{PAtk: 220, MAtk: 68, PAtkSpd: 293}},
		fineSteelArrow: {ID: fineSteelArrow, Type: "EtcItem", BodyPart: "lhand", Kind: "ARROW", Grade: 2, Price: 6},
	})
	m.gear, m.shopGear = indexGear(all, m.cheapest)
	m.shadows, m.shadowWeapons, m.arrows = indexShadows(all), indexShadowWeapons(all), indexArrows(all)
	src := m.multisells[shadowSword][0]
	src.list.rows = append(src.list.rows, shadowRow(shadowBow))
	m.multisells[shadowBow] = []multisellSource{{list: src.list, entry: len(src.list.rows) - 1}}
	return b
}

// TestShadowBowArrows checks that a shadow bow waits for its arrows as a
// permanent one does (bowWaits): carried without C-grade arrows it is not
// worn and the shop errand buys them (arrowWants); it is rented only when
// the shop errand would buy them (unarmedBow).
func TestShadowBowArrows(t *testing.T) {
	carriedShadowBow := Item{ObjectID: 304, TemplateID: shadowBow, Count: 1, BodySlot: partLRHand, ManaLeft: 300}
	cArrows := Item{ObjectID: 312, TemplateID: fineSteelArrow, Count: 500, BodySlot: partLHand}
	tests := []struct {
		name   string
		items  []Item
		setup  func(b *Brain)
		wear   bool // the gear errand wears the carried shadow bow
		arrows bool // the shop errand buys the C-grade arrows
		rent   int32
	}{
		{name: "carried, no arrows", items: []Item{carriedShadowBow}, arrows: true},
		{name: "carried, arrows carried", items: []Item{carriedShadowBow, cArrows}, wear: true},
		{name: "rented, no arrows", items: []Item{adenaStack(200000)}, rent: shadowBow},
		{name: "rented, arrows never bought", items: []Item{adenaStack(200000)}, setup: func(b *Brain) { b.persona.Shop.ArrowsMax = 0 }},
		{name: "rented, arrows carried, never bought", items: []Item{adenaStack(200000), cArrows}, setup: func(b *Brain) { b.persona.Shop.ArrowsMax = 0 }, rent: shadowBow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newShadowArcher(t, tt.items...)
			if tt.setup != nil {
				tt.setup(b)
			}
			w := b.worn()
			if got := b.shadowToWear(&w); (got.ObjectID == carriedShadowBow.ObjectID) != tt.wear {
				t.Fatalf("shadowToWear = %+v, want worn %v", got, tt.wear)
			}
			if got := slices.ContainsFunc(b.arrowWants(), func(r buyRow) bool { return r.Item == fineSteelArrow }); got != tt.arrows {
				t.Fatalf("arrowWants = %v: C arrows %v, want %v", b.arrowWants(), got, tt.arrows)
			}
			if o, ok := b.rental(t0); ok != (tt.rent != 0) || o.item != tt.rent {
				t.Fatalf("rental = %+v %v, want %d", o, ok, tt.rent)
			}
		})
	}
}
