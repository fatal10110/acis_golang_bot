package botclient

import (
	"maps"
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestWorkshopInspectionHunt: a workshop's inspect holds each target's
// recipe worth, its value up to RecipeValueMax (recipeWorth), the items it
// hunts with their worth sorted by item (huntWants), and its published hunt
// targets (huntTargets).
func TestWorkshopInspectionHunt(t *testing.T) {
	npcs := map[int32]datapack.NPC{huntToad: dropsOf(datapack.DropKindDrop, 70, huntPlateScroll, 2, 1, 3)}
	b := newHuntBrain(t, npcs, huntSpots()...)
	now := at(time.Second)
	w := b.inspection(now, false).Workshop
	if w == nil {
		t.Fatal("no workshop in the inspection of a workshop bot")
	}
	capped, limit := false, b.persona.Spots.RecipeValueMax
	for _, tg := range w.Targets {
		if tg.RecipeWorth != min(tg.Value, limit) {
			t.Errorf("target %d: recipe worth %d, want its value %d up to %d", tg.Product, tg.RecipeWorth, tg.Value, limit)
		}
		capped = capped || tg.Value > limit
	}
	if !capped {
		t.Fatalf("targets %+v, want one valued past RecipeValueMax %d", w.Targets, limit)
	}

	hunt := b.huntWants()
	var want []HuntWant
	for _, id := range slices.Sorted(maps.Keys(hunt)) {
		want = append(want, HuntWant{Item: id, Worth: hunt[id]})
	}
	if !slices.Contains(want, HuntWant{Item: huntPlateScroll, Worth: float64(limit)}) {
		t.Fatalf("hunt wants %+v, want the plate's scroll at RecipeValueMax %d", want, limit)
	}
	if !reflect.DeepEqual(w.HuntWants, want) {
		t.Errorf("inspect hunt wants %+v, want %+v", w.HuntWants, want)
	}
	if targets := slices.Sorted(maps.Keys(hunt)); !reflect.DeepEqual(w.HuntTargets, targets) || w.HuntSpoils {
		t.Errorf("inspect hunt targets %v (spoils %v), want %v without spoils", w.HuntTargets, w.HuntSpoils, targets)
	}

	// No cap below any value: the recipe worth is the value.
	b.persona.Spots.RecipeValueMax = math.MaxInt64
	for _, tg := range b.inspection(now, false).Workshop.Targets {
		if tg.RecipeWorth != tg.Value {
			t.Errorf("target %d uncapped: recipe worth %d, want its value %d", tg.Product, tg.RecipeWorth, tg.Value)
		}
	}
}
