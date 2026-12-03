package botclient

import (
	"slices"
	"testing"
)

// TestWorkshopBoardWants checks a workshop's wants on the board (DH1): each
// scroll it hunts, one unit at its capped worth (recipeWorth) but at most
// the adena past its workshop tier's floor, so salePays holds for it; a
// learned target's drop-only material at its reference price; none with
// no adena past the floor. They are sent once per demandGap and leave the
// board when the bot stops.
func TestWorkshopBoardWants(t *testing.T) {
	tests := []struct {
		name    string
		over    int64
		learned bool
		want    []wantPiece
	}{
		{name: "the scroll at its worth", over: 1_000_000, want: []wantPiece{{item: huntPlateScroll, units: 1, price: 200_000}}},
		{name: "the scroll at the adena left", over: 5000, want: []wantPiece{{item: huntPlateScroll, units: 1, price: 5000}}},
		{name: "no adena past the floor", over: 0},
		{name: "a learned target's material", over: 1_000_000, learned: true, want: []wantPiece{{item: wsOre, units: 1, price: 300}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newHuntBrain(t, nil, huntSpots()...)
			r := NewStoreRegistry(nil, nil, 5, 150)
			b.cfg.Market = r
			if tt.learned {
				b.world.Recipes.Dwarven = []int32{huntPlateRcp}
			}
			b.world.Apply(ItemList{Items: []Item{adenaStack(int32(b.floor(tierWorkshop) + tt.over))}}, t0)
			b.demandTick(t0)
			v, _ := r.snapshot(0, t0)
			var got []wantPiece
			for _, w := range v.wants {
				if w.owner != b.world.Self.ObjectID {
					t.Fatalf("want of owner %d", w.owner)
				}
				got = append(got, w.wantPiece)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("wants %+v, want %+v", got, tt.want)
			}
			for _, w := range got {
				if !b.salePays(int32(w.price)) {
					t.Fatalf("want %+v over what salePays allows", w)
				}
			}
			ver := r.boardVersion(t0)
			b.demandTick(at(demandGap))
			if r.boardVersion(at(demandGap)) != ver {
				t.Fatal("unchanged wants moved the version")
			}
			r.leave(b.world.Self.ObjectID)
			if v, _ := r.snapshot(0, t0); len(v.wants) != 0 {
				t.Fatalf("wants %+v after leave, want none", v.wants)
			}
		})
	}
}

// TestDemandSale checks the scroll sale of a scroll workshops want (DH1):
// it is priced at the highest want of the town's workshops and names only
// those whose want is that high; with no want, or a want of another
// scroll, the sale names every workshop at the reference price.
func TestDemandSale(t *testing.T) {
	ws1, ws2 := saleTownWs, saleTownWs+1
	tests := []struct {
		name   string
		wants  map[int32][]wantPiece
		owners []int32
		price  int32
	}{
		{name: "no want", owners: []int32{ws1, ws2}, price: salePrice},
		{name: "one wants it higher", wants: map[int32][]wantPiece{
			ws1: {{item: artisanScroll, units: 1, price: 60_000}}, ws2: {{item: artisanScroll, units: 1, price: 50_000}},
		}, owners: []int32{ws1}, price: 60_000},
		{name: "both at one price", wants: map[int32][]wantPiece{
			ws1: {{item: artisanScroll, units: 1, price: 40_000}}, ws2: {{item: artisanScroll, units: 1, price: 40_000}},
		}, owners: []int32{ws1, ws2}, price: 40_000},
		{name: "a want of another scroll", wants: map[int32][]wantPiece{
			ws1: {{item: falchScroll, units: 1, price: 60_000}},
		}, owners: []int32{ws1, ws2}, price: salePrice},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, r := newSaleTownBrain(t, 100_000, saleListing, orenTown, Point{X: orenTown.X + 300, Y: orenTown.Y, Z: orenTown.Z})
			for o, ps := range tt.wants {
				r.setWants(o, ps)
			}
			town, ok := r.town(orenTown)
			if !ok {
				t.Fatal("Oren is no board town")
			}
			owners, away, price := b.scrollSale(artisanScroll, town, at0())
			if !slices.Equal(owners, tt.owners) || away || price != tt.price {
				t.Fatalf("sale owners %v away %v price %d, want %v, false, %d", owners, away, price, tt.owners, tt.price)
			}
		})
	}
}
