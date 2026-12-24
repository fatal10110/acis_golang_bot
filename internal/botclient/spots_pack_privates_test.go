package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestSpotPackPrivatesUnset checks the neighbors' privates change nothing the
// present brain computes (#1108, #1501): with them on a spot, its fight input
// reads the mean, takes none of them, and the fight, the pack size and the fit
// are those of the spot without them, bit for bit.
func TestSpotPackPrivatesUnset(t *testing.T) {
	bare := tiWolves
	bare.Neighbors = []datapack.Neighbor{{NPCID: 20767, Level: 14, Combat: &bare.Mobs[0].Combat, Count: 2.5}}
	with := bare
	with.NeighborPrivates = []datapack.Neighbor{{NPCID: 20768, Level: 14, Combat: &bare.Mobs[0].Combat, Count: 2.5}, {NPCID: 20769, Level: 16, Combat: &bare.Mobs[0].Combat, Count: 2.5}}
	for _, potions := range []int32{0, 3, 13} {
		b := newSquireBrain(t, squire14, potions)
		bd := b.build()
		in := b.spotInput(&with, &bd, bd.Kit.SpotMargin, &crew{})
		if in.Reading != charmodel.ReadMean || len(in.NeighborPrivates) != 0 {
			t.Errorf("potions %d: spotInput reading %v with %d privates, want the mean and none", potions, in.Reading, len(in.NeighborPrivates))
		}
		want, wantOK := b.spotFight(&bare, &bd, bd.Kit.SpotMargin, &crew{})
		if got, ok := b.spotFight(&with, &bd, bd.Kit.SpotMargin, &crew{}); got != want || ok != wantOK || !ok {
			t.Errorf("potions %d: spotFight = %+v, %v; want %+v, %v", potions, got, ok, want, wantOK)
		}
		if b.spotFits(&with, at(time.Second)) != b.spotFits(&bare, at(time.Second)) {
			t.Errorf("potions %d: the privates changed the fit", potions)
		}
	}
	if got, want := spotPack(&with), spotPack(&bare); got != want {
		t.Errorf("spotPack = %v with the privates, %v without", got, want)
	}
	if got, want := with.NeighborCount(), bare.NeighborCount(); got != want {
		t.Errorf("NeighborCount = %v with the privates, %v without", got, want)
	}
}
