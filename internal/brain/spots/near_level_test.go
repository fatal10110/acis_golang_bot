package spots

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// crowded is the toads of tiToads27, a lower spot of a level 14 squire, with n werewolf
// chieftains of other makers around it: the mean weighs them with the toads (a toad's
// bite and a chieftain's, averaged), the reading that adds the neighbors as attackers
// (charmodel.ReadAdded) takes each of them in full.
func crowded(n float64) datapack.Spot {
	sp := tiToads27
	sp.Neighbors = []datapack.Neighbor{{NPCID: 20767, Level: 12, Combat: &werewolfChieftain, Count: n}}
	return sp
}

// TestDemandFitsReadsTheNeighbors holds the pack reading of a lower demand spot (#1501): the
// spot of a level 14 squire the mean passes, with a crowd of neighbors around it, is refused
// by DemandFits while LowerFits, the fallback's fit (#1425), passes it as it always has with
// the switch on and off; a spot with no neighbor is judged alike by both, and a spot whose
// monsters are all passive is judged by what the bot kills there, which the mean leaves
// unjudged.
func TestDemandFitsReadsTheNeighbors(t *testing.T) {
	passive := crowded(8)
	passive.Aggressive, passive.Mobs = 0, nil
	passive.Monsters = []datapack.Mob{{Level: 5, Count: 5, Combat: giantToad}}
	for _, tt := range []struct {
		name                string
		spot                datapack.Spot
		lower, fitDm, reads bool
	}{
		{"no neighbor", tiToads27, true, true, true},
		{"a crowd of neighbors", crowded(8), true, false, false},
		{"a passive spot, no threat of its own", passive, true, false, false},
		{"a spot not under the level window", tiOrcs01, false, false, true},
	} {
		for _, near := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, near %v", tt.name, near), func(t *testing.T) {
				// A level 14 squire is over a spot of level 5 monsters by the window.
				r := newRig(t, squire14, 3, nil, tt.spot)
				r.p.DemandNearLevel = near
				s := r.spots()
				if got := s.LowerFits(&tt.spot, at(0)); got != tt.lower {
					t.Errorf("near %v: LowerFits = %v, want %v: the fallback's fit does not change with the switch", near, got, tt.lower)
				}
				if got := s.DemandFits(&tt.spot, at(0)); got != tt.fitDm {
					t.Errorf("near %v: DemandFits = %v, want %v", near, got, tt.fitDm)
				}
				if got := s.DemandReadFits(&tt.spot, at(0)); got != tt.reads {
					t.Errorf("near %v: DemandReadFits = %v, want %v", near, got, tt.reads)
				}
			})
		}
	}
}

// TestReadOddsHaveTheirOwnMemo holds that a pick that asks a spot both ways gets each its
// own answer: the running pick's memo keys the mean and the reading apart.
func TestReadOddsHaveTheirOwnMemo(t *testing.T) {
	sp := crowded(8)
	for _, mean := range []bool{true, false} {
		r := newRig(t, squire14, 3, nil, sp)
		s := r.spots()
		opened := s.openFights(at(0))
		var fits, reads bool
		if mean {
			fits, reads = s.packFits(&sp, at(0)), s.readFits(&sp, at(0))
		} else {
			reads, fits = s.readFits(&sp, at(0)), s.packFits(&sp, at(0))
		}
		s.closeFights(opened)
		if !fits || reads {
			t.Errorf("mean first %v: the mean fits %v and the reading %v within one pick, want true and false", mean, fits, reads)
		}
	}
}

// TestNearerWants holds claimOrder's order of the want spots by their level (#1501): a run of
// want spots in the order the value gave them is put nearest the bot's level first, and a
// plain spot between two keeps its place, so no want spot passes a plain one; with the switch
// off it is the order of today. The cands rank by the walk (no value), spot 0 the nearest.
func TestNearerWants(t *testing.T) {
	spotsOf := []datapack.Spot{farmSpot("far-level", 1, 3, 8), farmSpot("near-level", 2, 12, 16), farmSpot("plain", 3, 18, 22), farmSpot("near-level2", 4, 12, 17)}
	cands := func() []Cand {
		return []Cand{{I: 0, D: 10, Line: 10}, {I: 1, D: 20, Line: 20}, {I: 2, D: 30, Line: 30}, {I: 3, D: 40, Line: 40}}
	}
	for _, tt := range []struct {
		name string
		near bool
		want []int
		low  []int
	}{
		{"off: the order of the walk", false, []int{0, 1, 2, 3}, []int{0, 1, 3}},
		{"on: the run of two", true, []int{1, 0, 2, 3}, []int{0, 1}},
		{"on: a plain spot between two keeps its place", true, []int{0, 1, 2, 3}, []int{1, 3}},
		{"on: no want spot", true, []int{0, 1, 2, 3}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := claimer(t, splitNav(t), botclient.NewSpotRegistry(spotsOf, 1), 20)
			s.p.DemandNearLevel = tt.near
			var low []Cand
			for _, i := range tt.low {
				low = append(low, Cand{I: i})
			}
			order, _ := s.claimOrderWants(cands(), s.wantSpots(low), at(0))
			if want := tt.want; !slices.Equal(order[:len(want)], want) {
				t.Errorf("order %v, want it to begin %v", order, want)
			}
		})
	}
}

// TestNearerWantsRunsEndAtTheClaimParts holds that a want spot is ordered among the want spots of
// its own claim part: a plain spot beyond MaxTravel splits no run of the in-reach ones (it is
// claimed after them whatever the order), and where the undead tier changes a run ends, an
// undead hunter's undead spots staying first (#1501).
func TestNearerWantsRunsEndAtTheClaimParts(t *testing.T) {
	spotsOf := []datapack.Spot{farmSpot("far-level", 1, 3, 8), farmSpot("plain", 2, 18, 22), farmSpot("near-level", 3, 12, 16)}
	newS := func() *Spots {
		s := claimer(t, splitNav(t), botclient.NewSpotRegistry(spotsOf, 1), 20)
		s.p.DemandNearLevel = true
		return s
	}
	t.Run("a plain spot beyond reach splits no run", func(t *testing.T) {
		s := newS()
		s.p.Spots.MaxTravel = 1000
		cands := []Cand{{I: 0, D: 10, Line: 10}, {I: 1, D: 20, Line: 5000}, {I: 2, D: 30, Line: 30}}
		order, n := s.claimOrderWants(cands, map[int]bool{0: true, 2: true}, at(0))
		if want := []int{2, 0, 1}; !slices.Equal(order, want) || n != 2 {
			t.Errorf("order %v, n %d, want %v, n 2: the near-level want spot first among the two in reach", order, n, want)
		}
	})
	t.Run("a want spot beyond reach stays beyond", func(t *testing.T) {
		s := newS()
		s.p.Spots.MaxTravel = 1000
		cands := []Cand{{I: 0, D: 10, Line: 10}, {I: 1, D: 20, Line: 20}, {I: 2, D: 30, Line: 5000}}
		order, n := s.claimOrderWants(cands, map[int]bool{0: true, 2: true}, at(0))
		if want := []int{0, 1, 2}; !slices.Equal(order, want) || n != 2 {
			t.Errorf("order %v, n %d, want %v, n 2", order, n, want)
		}
	})
	for _, tt := range []struct {
		name   string
		undead map[int]bool
		want   []int
	}{
		{"no undead spot: nearer first", nil, []int{2, 0}},
		{"the undead spot stays first", map[int]bool{0: true}, []int{0, 2}},
		{"both undead: nearer first", map[int]bool{0: true, 2: true}, []int{2, 0}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newS()
			cands := []Cand{{I: 0}, {I: 2}}
			s.nearerWants(cands, map[int]bool{0: true, 2: true}, tt.undead)
			if got := []int{cands[0].I, cands[1].I}; !slices.Equal(got, tt.want) {
				t.Errorf("order %v, want %v", got, tt.want)
			}
		})
	}
}

// TestDemandClaimTakesTheNearerWantSpot holds claimSpot over two lower want spots: with the
// switch on the one nearer the bot's level is claimed, off the one nearer by the walk.
func TestDemandClaimTakesTheNearerWantSpot(t *testing.T) {
	for _, near := range []bool{false, true} {
		reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("d", 2000, 3, 8), farmSpot("b", 3000, 14, 16)}, 1)
		s := claimer(t, splitNav(t), reg, 20)
		s.p.DemandNearLevel = near
		here, _ := s.walker.Locate(Point{X: 1000, Y: 2000})
		var low []Cand
		for i := range 2 {
			at, _ := s.spotPoint(i, here)
			d, _ := s.navDistance(here, at)
			low = append(low, Cand{I: i, D: d, Line: float64(1000 * (i + 1)), At: at.At})
		}
		s.Hooks().DemandCands = func(walk.NavPoint, time.Time) []Cand { return low }
		s.Hooks().ClaimWantsAt = func(_ int, lower bool, _ time.Time) bool { return lower }
		s.pickSpot(at(time.Second))
		want := 0
		if near {
			want = 1
		}
		if f := s.Farm(); !f.Held || f.Spot != want || !f.Demand {
			t.Errorf("near %v: farm %+v, want the demand spot %d", near, f, want)
		}
	}
}

// TestLowerFallbackIgnoresTheSwitch holds that the fallback of #1425 does not change: a bot
// with no spot of its level and two spots under its window claims the same one with the
// switch on as off, the highest monsters first, whatever the reading would say of either.
func TestLowerFallbackIgnoresTheSwitch(t *testing.T) {
	for _, near := range []bool{false, true} {
		reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("far-level", 2000, 3, 8), farmSpot("near-level", 3000, 11, 15)}, 1)
		s := claimer(t, splitNav(t), reg, 20)
		s.p.DemandNearLevel = near
		s.pickSpot(at(time.Second))
		if f := s.Farm(); !f.Held || f.Spot != 1 || !f.Lower || f.Demand {
			t.Errorf("near %v: farm %+v, want the lower spot of the highest monsters, held as a fallback", near, f)
		}
	}
}
