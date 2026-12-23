package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
)

func wantOf(item int32) func() []needs.Want {
	return func() []needs.Want {
		return []needs.Want{{Row: needs.Row{Item: item, Count: 1}, Tier: needs.TierGear}}
	}
}

// TestNeedsListIsHeldPerBrain holds that a brain has one list, that the
// brains of one table have each their own, and that the list is no place of
// the feature table.
func TestNeedsListIsHeldPerBrain(t *testing.T) {
	a := newTableBrain(t, botclient.Persona{})
	b := newTableBrain(t, botclient.Persona{})
	first := a.needsList()
	if first == nil || first != a.needsList() {
		t.Error("a brain's list is not one value")
	}
	if a.needsList() == b.needsList() {
		t.Error("two brains share a list")
	}
	if slices.Contains(layerOrder, "needs") {
		t.Error(`"needs" is a place of the layer order`)
	}
}

// TestNeedsAddDerivesTheLayer holds that a provider's feature and layer are
// the place and its index in the layer order, whatever the order of the
// calls: gear is below dyes and multisell in the layer order.
func TestNeedsAddDerivesTheLayer(t *testing.T) {
	b := newTableBrain(t, botclient.Persona{})
	b.needsAdd("multisell", needs.Provider{Wants: wantOf(3)})
	b.needsAdd("dyes", needs.Provider{Wants: wantOf(2)})
	b.needsAdd("gear", needs.Provider{Wants: wantOf(1)})
	var features []string
	var ids []int32
	for _, w := range b.needsList().Wants() {
		ids = append(ids, w.Item)
		features = append(features, w.Feature)
	}
	if !slices.Equal(ids, []int32{1, 2, 3}) || !slices.Equal(features, []string{"gear", "dyes", "multisell"}) {
		t.Errorf("wants = %v from %v, want the layer order gear, dyes, multisell", ids, features)
	}
	b.needsAdd("loot", needs.Provider{Keeps: func(id int32) bool { return id == 77 }})
	if !b.needsList().Keeps(77) || b.needsList().Keeps(78) {
		t.Error("a provider's keeps is not read through the list")
	}
}

// TestNeedsAddUnknownPlace holds that a place outside the layer order is a
// wiring bug and panics.
func TestNeedsAddUnknownPlace(t *testing.T) {
	b := newTableBrain(t, botclient.Persona{})
	defer func() {
		if recover() == nil {
			t.Error("a provider from an unknown place did not panic")
		}
	}()
	b.needsAdd("nowhere", needs.Provider{Wants: wantOf(1)})
}
