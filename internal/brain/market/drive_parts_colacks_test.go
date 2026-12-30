package market

import (
	"maps"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The other materials of the piece's chain no merchant sells: coLow and coHigh with ids under and
// over the part's, coNone one no monster gives.
const (
	coLow  = wsPart - 10
	coHigh = wsPart + 10
	coNone = wsPart + 20
)

// TestSpecWantPiecesPartBesideDrops: the part is wanted beside materials monsters drop or spoil,
// which the workshop asks for at the same time (#1587): one piece's parts while such a material
// lacks for that piece, three pieces' once one craft lacks the part alone or nothing. A material no
// monster gives still leaves the part unwanted.
func TestSpecWantPiecesPartBesideDrops(t *testing.T) {
	ing := func(id, n int32) datapack.Ingredient { return datapack.Ingredient{ItemID: id, Count: n} }
	// wants are the units of the piece's wants, by item: wsOre is the dear targets', none of the
	// piece's.
	wants := func(r *rig) map[int32]int32 {
		out := make(map[int32]int32)
		for _, w := range r.m.wantPieces() {
			out[w.Item()] = w.Units()
		}
		delete(out, wsOre)
		return out
	}
	tests := []struct {
		name          string
		mats          []datapack.Ingredient // beside the eight parts
		drop, spoil   []int32               // what a monster gives, the part among the drops
		parts, coHeld int32                 // parts and coHigh's (else coLow's) held in the private warehouse
		want          map[int32]int32
	}{
		{
			name: "a drop lacking: one piece's parts beside it", mats: []datapack.Ingredient{ing(coHigh, 5)}, drop: []int32{coHigh},
			want: map[int32]int32{wsPart: 8, coHigh: 5},
		},
		{
			name: "a drop under the part's id", mats: []datapack.Ingredient{ing(coLow, 5)}, drop: []int32{coLow},
			want: map[int32]int32{wsPart: 8, coLow: 5},
		},
		{
			name: "drops on both sides of the part", mats: []datapack.Ingredient{ing(coLow, 2), ing(coHigh, 5)}, drop: []int32{coLow, coHigh},
			want: map[int32]int32{wsPart: 8, coLow: 2, coHigh: 5},
		},
		{
			name: "a spoil lacking", mats: []datapack.Ingredient{ing(coHigh, 5)}, spoil: []int32{coHigh},
			want: map[int32]int32{wsPart: 8, coHigh: 5},
		},
		{
			name: "a few parts held, a drop lacking: the rest of one piece's", mats: []datapack.Ingredient{ing(coHigh, 5)}, drop: []int32{coHigh}, parts: 3,
			want: map[int32]int32{wsPart: 5, coHigh: 5},
		},
		{
			name: "a piece's parts held, its drop lacking: no more parts", mats: []datapack.Ingredient{ing(coHigh, 5)}, drop: []int32{coHigh}, parts: 8,
			want: map[int32]int32{coHigh: 5},
		},
		{
			name: "a piece complete: the next two lack parts and the drop", mats: []datapack.Ingredient{ing(coHigh, 5)}, drop: []int32{coHigh}, parts: 8, coHeld: 5,
			want: map[int32]int32{wsPart: 16},
		},
		{
			name: "the drop held for a piece: three pieces' parts", mats: []datapack.Ingredient{ing(coHigh, 5)}, drop: []int32{coHigh}, coHeld: 5,
			want: map[int32]int32{wsPart: 24},
		},
		{
			name: "a material no monster gives beside the drop: no part", mats: []datapack.Ingredient{ing(coHigh, 5), ing(coNone, 1)}, drop: []int32{coHigh},
			want: map[int32]int32{coHigh: 5, coNone: 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := partRig(t, tt.mats, true, func(dp *datapack.Datapack) {
				for _, id := range []int32{coLow, coHigh, coNone} {
					dp.Prices[id] = 10
				}
				var cats []datapack.DropCategory
				give := func(kind datapack.DropKind, ids []int32) {
					for _, id := range ids {
						cats = append(cats, datapack.DropCategory{Kind: kind, Chance: 100, Drops: []datapack.Drop{{ItemID: id, Min: 1, Max: 1, Chance: 100}}})
					}
				}
				give(datapack.DropKindDrop, append([]int32{wsPart}, tt.drop...))
				give(datapack.DropKindSpoil, tt.spoil)
				dp.NPCs = maps.Clone(dp.NPCs)
				if dp.NPCs == nil {
					dp.NPCs = make(map[int32]datapack.NPC)
				}
				dp.NPCs[9990] = datapack.NPC{ID: 9990, Type: "Monster", Drops: cats}
			})
			r.wh = nil
			r.useWarehouse()
			var held []botclient.WarehouseItem
			if tt.parts > 0 {
				held = append(held, botclient.WarehouseItem{ObjectID: 701, TemplateID: wsPart, Count: tt.parts})
			}
			if tt.coHeld > 0 {
				held = append(held, botclient.WarehouseItem{ObjectID: 702, TemplateID: coHigh, Count: tt.coHeld})
			}
			r.know(held...)
			r.realPartHook()
			if got := wants(r); !maps.Equal(got, tt.want) {
				t.Fatalf("wants = %v, want %v", got, tt.want)
			}
		})
	}
}
