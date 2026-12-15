package botclient_test

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The spec of the monsters of neighboring makers around a spot (#1110).

// neighbored is sp with the neighbors: kinds of aggressive monsters of other
// makers within their aggro range of it, each with how many of them a bot
// there has about it.
func neighbored(sp datapack.Spot, neighbors ...datapack.Neighbor) datapack.Spot {
	sp.Neighbors = neighbors
	return sp
}

// Features: spots, danger.
//
// A spot whose own monsters fit the hunter is refused when the aggressive
// monsters of neighboring makers make the threats too much for it, and the
// next spot is claimed; neighbors of the spot's own kind, or too few of a
// stronger one, leave the near spot claimed as before.
func TestSpecHunterRefusesNeighbors(t *testing.T) {
	lieutenant := orcLieutenant
	brute := orcBrute
	for _, tt := range []struct {
		name      string
		neighbors []datapack.Neighbor
		want      int32
	}{
		{name: "no neighbor", want: 700},
		{name: "neighbors of the spot's own kind", neighbors: []datapack.Neighbor{{NPCID: 1, Level: 11, Combat: &lieutenant, Count: 6}}, want: 700},
		{name: "a stronger kind that reaches little of the spot", neighbors: []datapack.Neighbor{{NPCID: 3, Level: 18, Combat: &brute, Count: 0.2}}, want: 700},
		{name: "a stronger kind that reaches much of the spot", neighbors: []datapack.Neighbor{{NPCID: 3, Level: 18, Combat: &brute, Count: 16}}, want: 1500},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := onSpots(t, neighbored(packSpot("near", 700), tt.neighbors...), packSpot("far", 1500))
			s := newSpec(t, cfg)
			s.enter(armedHunter())
			s.walksToSpot(tt.want)
		})
	}
}
