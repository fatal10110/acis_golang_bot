package spots

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestSpotPackPrivatesUnset is botclient's TestSpotPackPrivatesUnset for the
// new brain: the neighbors' privates on a spot (#1108, #1501) leave its fight
// input on the mean and take none of them, and the fight, the pack size and
// the fit are those of the spot without them, bit for bit.
func TestSpotPackPrivatesUnset(t *testing.T) {
	bare := tiWolves
	bare.Neighbors = []datapack.Neighbor{{NPCID: 20767, Level: 14, Combat: &bare.Mobs[0].Combat, Count: 2.5}}
	with := bare
	with.NeighborPrivates = []datapack.Neighbor{{NPCID: 20768, Level: 14, Combat: &bare.Mobs[0].Combat, Count: 2.5}, {NPCID: 20769, Level: 16, Combat: &bare.Mobs[0].Combat, Count: 2.5}}
	for _, potions := range []int32{0, 3, 13} {
		r := newRig(t, squire14, potions, nil)
		s, bd := r.spots(), r.built()
		in := s.SpotInput(&with, &bd, bd.Kit.SpotMargin, Crew{})
		if in.Reading != charmodel.ReadMean || len(in.NeighborPrivates) != 0 {
			t.Errorf("potions %d: SpotInput reading %v with %d privates, want the mean and none", potions, in.Reading, len(in.NeighborPrivates))
		}
		wk, wd, wok := s.PackFight(&bare, &bd, bd.Kit.SpotMargin, Crew{})
		if k, d, ok := s.PackFight(&with, &bd, bd.Kit.SpotMargin, Crew{}); k != wk || d != wd || ok != wok || !ok {
			t.Errorf("potions %d: PackFight = %v, %v, %v; want %v, %v, %v", potions, k, d, ok, wk, wd, wok)
		}
		if s.PackFits(&with, at(0)) != s.PackFits(&bare, at(0)) {
			t.Errorf("potions %d: the privates changed the fit", potions)
		}
	}
	if got, want := spotPack(&with), spotPack(&bare); got != want {
		t.Errorf("spotPack = %v with the privates, %v without", got, want)
	}
}
