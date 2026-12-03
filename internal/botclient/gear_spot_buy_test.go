package botclient

import "testing"

// TestSpotSetBuyPlan checks that what the bot buys and keeps does not follow
// its spot (#1040): wearing the STR set and carrying the evasion set and the
// heavy chest, the set plan (bestSet on shopPool, against the reference
// monster, as freshPlan buys) and keepsForSet give the verdict they give
// with no spot at the harmless and deadly spots too, though the harmless
// spot keeps the heavy chest off (the mix bestSet weighs the plan against
// is filtered by the plan's own model, beatsPieceBy).
func TestSpotSetBuyPlan(t *testing.T) {
	items := append(append(setItems(501, strChest, strLegs, true), setItems(511, evaChest, evaLegs, false)...),
		Item{ObjectID: 521, TemplateID: heavyChest, Count: 1, BodySlot: bodyParts["chest"]})
	type verdict struct {
		planned bool
		chest   int32
		keeps   [3]bool
	}
	at := func(spot int) (verdict, bool) {
		b := newSpotSetBrain(t, 10, items...)
		b.persona.Gear.Buy = true
		if spot >= 0 {
			farm(b, spot)
		}
		w := b.worn()
		plan, ok := b.bestSet(&w, b.shopPool(), b.valuer())
		v := verdict{planned: ok, chest: plan.pieces[slotBody]}
		for i, obj := range []int32{511, 512, 521} {
			v.keeps[i] = b.keepsForSet(b.world.Inventory.Items[obj], &w)
		}
		return v, b.beatsPiece(b.world.Inventory.Items[521], &w, true)
	}
	want, _ := at(-1)
	for _, tt := range []struct {
		name  string
		spot  int
		heavy bool
	}{{"harmless spot", spotHarmless, false}, {"deadly spot", spotDeadly, true}} {
		t.Run(tt.name, func(t *testing.T) {
			got, heavy := at(tt.spot)
			if heavy != tt.heavy {
				t.Fatalf("the spot wears the heavy chest: %v, want %v", heavy, tt.heavy)
			}
			if got != want {
				t.Errorf("buy verdict %+v, want %+v as with no spot", got, want)
			}
		})
	}
}

// TestSpotSetBuysPiece checks the piece buy gate (buysPiece): wearing the
// STR set, the bot buys a chest alone only where it would wear it both at
// its spot and against the reference monster, so never the heavy chest at
// the harmless spot, where it would stay in the bag, and never the plain
// one, which beats the STR set nowhere.
func TestSpotSetBuysPiece(t *testing.T) {
	tests := []struct {
		name string
		spot int // -1 for none
		id   int32
		want bool
	}{
		{"heavy chest with no spot", -1, heavyChest, true},
		{"heavy chest at the deadly spot", spotDeadly, heavyChest, true},
		{"heavy chest at the harmless spot", spotHarmless, heavyChest, false},
		{"plain chest at the deadly spot", spotDeadly, plainChest, false},
		{"plain chest at the harmless spot", spotHarmless, plainChest, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newSpotSetBrain(t, 10, setItems(501, strChest, strLegs, true)...)
			if tt.spot >= 0 {
				farm(b, tt.spot)
			}
			w := b.worn()
			if got := b.buysPiece(tt.id, &w); got != tt.want {
				t.Errorf("buysPiece(%d) = %v, want %v", tt.id, got, tt.want)
			}
		})
	}
}
