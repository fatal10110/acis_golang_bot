package botclient

import (
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestStatusHuntTargets checks the organizer's workshop inputs on the
// snapshot (#1019): a workshop's hunt targets (huntWants' templates, sorted)
// kept for huntTargetsEvery, and the drop and spoil templates of the spot
// its leader farms; none for a bot of another preset, nor for a spot held
// outside a party.
func TestStatusHuntTargets(t *testing.T) {
	toad := dropsOf(datapack.DropKindDrop, 70, huntPlateScroll, 2, 1, 3)
	toad.Drops = append(toad.Drops, datapack.DropCategory{
		Kind: datapack.DropKindSpoil, Chance: 100,
		Drops: []datapack.Drop{{ItemID: wsGem, Min: 1, Max: 1, Chance: 50}, {ItemID: wsOre, Min: 1, Max: 1, Chance: 50}},
	})
	npcs := map[int32]datapack.NPC{huntToad: toad}
	now := at(time.Second)

	t.Run("workshop leading at its spot", func(t *testing.T) {
		b := newHuntBrain(t, npcs, huntSpots()...)
		workshopLeads(t, b)
		b.spot.idx, b.spot.held = 1, true
		b.publishStatus(now, true)
		st := b.Status()
		want := slices.Sorted(maps.Keys(b.huntWants()))
		if len(want) == 0 || !slices.Contains(want, huntPlateScroll) {
			t.Fatalf("hunt wants %v, want the plate's scroll among them", want)
		}
		if !reflect.DeepEqual(st.HuntTargets, want) || st.HuntSpoils {
			t.Fatalf("hunt targets %v (spoils %v), want %v without spoils", st.HuntTargets, st.HuntSpoils, want)
		}
		if got, want := st.SpotDrops, []int32{huntPlateScroll}; !reflect.DeepEqual(got, want) {
			t.Fatalf("spot drops %v, want %v", got, want)
		}
		if got, want := st.SpotSpoils, []int32{wsOre, wsGem}; !reflect.DeepEqual(got, want) {
			t.Fatalf("spot spoils %v, want %v", got, want)
		}

		// No more targets: the published ones stand until huntTargetsEvery passed.
		b.persona.Spots.HuntWeight, b.persona.Spots.ProjectHuntWeight = 0, 0
		b.publishStatus(now.Add(huntTargetsEvery-time.Second), true)
		if got := b.Status().HuntTargets; !reflect.DeepEqual(got, want) {
			t.Fatalf("hunt targets before huntTargetsEvery %v, want %v", got, want)
		}
		b.publishStatus(now.Add(huntTargetsEvery), true)
		if got := b.Status().HuntTargets; got != nil {
			t.Fatalf("hunt targets after huntTargetsEvery %v, want none", got)
		}
	})

	t.Run("workshop solo at its spot", func(t *testing.T) {
		b := newHuntBrain(t, npcs, huntSpots()...)
		linkBrain(b, standing{})
		b.spot.idx, b.spot.held = 1, true
		b.publishStatus(now, true)
		if st := b.Status(); len(st.HuntTargets) == 0 || st.SpotDrops != nil || st.SpotSpoils != nil {
			t.Fatalf("hunt targets %v, spot drops %v and spoils %v; want targets and no spot items", st.HuntTargets, st.SpotDrops, st.SpotSpoils)
		}
	})

	t.Run("farmer", func(t *testing.T) {
		b := newTripBrain(t)
		linkBrain(b, standing{})
		b.publishStatus(now, true)
		if st := b.Status(); st.HuntTargets != nil || st.HuntSpoils {
			t.Fatalf("hunt targets %v (spoils %v), want none", st.HuntTargets, st.HuntSpoils)
		}
	})
}
