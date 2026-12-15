package botclient

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestSpotPackNeighbors checks the neighbors count in the pack size (#1110):
// the monsters within reach add to the drawn share of the spot's own, and a
// spot with no aggressive monster of its own has no pack.
func TestSpotPackNeighbors(t *testing.T) {
	nb := []datapack.Neighbor{{NPCID: 1, Count: 1.5}, {NPCID: 2, Count: 0.5}}
	tests := []struct {
		name string
		spot datapack.Spot
		want float64
	}{
		{name: "none", spot: datapack.Spot{Aggressive: 4, AggroRange: 1000, Area: 1e5}, want: 4},
		{name: "added to the share drawn", spot: datapack.Spot{Aggressive: 4, AggroRange: 1000, Area: 1e5, Neighbors: nb}, want: 6},
		{name: "no aggressive monster of its own", spot: datapack.Spot{Area: 1e5, Neighbors: nb}, want: 0},
	}
	for _, tt := range tests {
		if got := spotPack(&tt.spot); got != tt.want {
			t.Errorf("%s: spotPack = %v, want %v", tt.name, got, tt.want)
		}
	}
}
