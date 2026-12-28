package market

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestSpecNoteHeldPartsWorn: of the drive's parts only those of an unequipped stack are reported, as
// only those a customer sale posts (saleItems); the next report sees one taken off and put on again.
func TestSpecNoteHeldPartsWorn(t *testing.T) {
	reg := botclient.NewStoreRegistry([]Point{{}, farTown}, nil, 5, 150)
	reg.SetDrive(&botclient.DriveBoard{Parts: []int32{wsPart}})
	worn := func(on bool) botclient.Item {
		return botclient.Item{ObjectID: 702, TemplateID: wsPart, Count: 8, Equipped: on}
	}
	r := newTradeRig(t, reg, selfID, adena(20000), worn(true))
	for i, step := range []struct {
		on   bool
		want int32
	}{{on: true}, {want: 8}, {on: true}} {
		r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(20000), worn(step.on)}}, t0)
		r.m.noteHeldParts(t0)
		if got := reg.HeldParts(t0)[selfID][wsPart]; got != step.want {
			t.Fatalf("step %d: held = %d, want %d", i, got, step.want)
		}
	}
}
