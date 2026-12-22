package spots

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestClaimOrderWalkThenBeyond holds claimOrder with no value to rank by: the
// walk orders the candidates, those within MaxTravel in straight line before
// those beyond it.
func TestClaimOrderWalkThenBeyond(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("a", 1, 18, 22), farmSpot("b", 2, 18, 22), farmSpot("c", 3, 18, 22), farmSpot("d", 4, 18, 22)}, 1)
	s := claimer(t, splitNav(t), reg, 20)
	reach := float64(s.p.Spots.MaxTravel)
	cands := []Cand{{I: 0, D: 50, Line: reach + 1}, {I: 1, D: 300, Line: 100}, {I: 2, D: 100, Line: 100}, {I: 3, D: 10, Line: reach + 5}}
	order, n := s.claimOrder(cands, at(0))
	if want := []int{2, 1, 3, 0}; !slices.Equal(order, want) || n != 2 {
		t.Errorf("order %v within %d, want %v within 2", order, n, want)
	}
}

// TestAshoreOnDryGround holds the pick's start: a bot not in water picks from
// where it stands.
func TestAshoreOnDryGround(t *testing.T) {
	s := claimer(t, splitNav(t), botclient.NewSpotRegistry(nil, 1), 20)
	here, ok := s.walker.Locate(Point{X: 1000, Y: 2000})
	if !ok {
		t.Fatal("off the navigation")
	}
	if got, ok := s.ashore(here); !ok || got.At != here.At {
		t.Errorf("ashore = %+v %v, want where it stands", got.At, ok)
	}
}

// TestReweighKeepsTheClaimOfASoloBot holds the spot weight handler: a solo bot's
// weight is 1 and a reweigh moves nothing.
func TestReweighKeepsTheClaimOfASoloBot(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("a", 2000, 18, 22)}, 1)
	s := claimer(t, splitNav(t), reg, 20)
	s.Reweigh()
	s.pickSpot(at(0))
	s.Reweigh()
	if reg.Held(0) != 1 || s.Farm().Weight != 1 {
		t.Errorf("held %d, weight %d, want 1 and 1", reg.Held(0), s.Farm().Weight)
	}
	// A claim weighed to a party's size moves to the weight of a solo bot.
	reg.Reweigh(0, false, 1, 4)
	s.visit.weight = 4
	s.Reweigh()
	if reg.Held(0) != 1 || s.Farm().Weight != 1 {
		t.Errorf("after a party's end held %d, weight %d, want 1 and 1", reg.Held(0), s.Farm().Weight)
	}
}
