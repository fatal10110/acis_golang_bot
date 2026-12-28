package project

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestSaleNamesNoFullBook (#1614): a workshop whose roster book has no place for the recipe the
// scroll teaches is named by no post, listed in town or out hunting, whatever town its entry says;
// the room is the server's, as the seller was sent it.
func TestSaleNamesNoFullBook(t *testing.T) {
	for _, tt := range []struct {
		name   string
		room   int32
		town   int
		listed bool
		want   []int32
	}{
		{name: "full, listed", room: 1, listed: true, want: []int32{shopB}},
		{name: "full, out hunting", room: 1, want: []int32{shopB}},
		{name: "full, listed here, its entry elsewhere", room: 1, town: 1, listed: true, want: []int32{shopB}},
		{name: "a place left", room: 2, want: []int32{shopA, shopB}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, noProject, adena(5000), scrollOf(10, scMid))
			r.w.Self.StorageLimits.DwarfRecipe = tt.room
			if tt.listed {
				r.workshop(shopA, 100, 5)
			}
			r.workshop(shopB, 1500, 5)
			r.rosterOf(shopA, tt.town, 5, []int32{rShirt}, nil)
			owners, _ := r.pj.saleOwners(scMid, 0, t0)
			if !slices.Equal(owners, tt.want) {
				t.Fatalf("owners %v, want %v", owners, tt.want)
			}
		})
	}
}

// TestSaleDropsFullBook (#1614): a posted sale every named workshop of which has no place left is
// dropped at once, as one they all know the recipe of.
func TestSaleDropsFullBook(t *testing.T) {
	r := newRig(t, nil, noProject, adena(5000), scrollOf(10, scMid))
	r.workshop(shopA, 100, 5)
	r.armPost()
	if !r.pj.PostScrollSale(t0) {
		t.Fatal("no post")
	}
	r.w.Self.StorageLimits.DwarfRecipe = 1
	r.pj.Tick(t0)
	if r.tr.Hand().ID == 0 {
		t.Fatal("dropped though the named workshop has no roster entry")
	}
	r.rosterOf(shopA, 0, 5, []int32{rShirt}, nil)
	r.pj.Tick(t0)
	if id := r.tr.Hand().ID; id != 0 {
		t.Fatalf("post %d still held, want it dropped: no buyer", id)
	}
}

// TestSaleNamesBookThatMakesRoom (#1614): a new brain's workshop with a full book deletes a recipe
// for a scroll it does not skip, so a post names it; one it skips names it not.
func TestSaleNamesBookThatMakesRoom(t *testing.T) {
	for _, tt := range []struct {
		name  string
		skips []int32
		want  []int32
	}{
		{name: "it takes the scroll", want: []int32{shopA, shopB}},
		{name: "it skips the scroll", skips: []int32{scMid}, want: []int32{shopB}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, noProject, adena(5000), scrollOf(10, scMid))
			r.w.Self.StorageLimits.DwarfRecipe = 1
			r.workshop(shopA, 100, 5)
			r.workshop(shopB, 1500, 5)
			// Its entry names another town: only the full book's own rule reads its skips.
			var e botclient.RosterEntry
			e.SetTown(1)
			e.SetCreateItem(5)
			e.SetBook([]int32{rShirt})
			e.SetSkip(tt.skips)
			e.SetReadsDrive(true)
			r.cfg.Market.SetRoster(shopA, &e)
			owners, _ := r.pj.saleOwners(scMid, 0, t0)
			if !slices.Equal(owners, tt.want) {
				t.Fatalf("owners %v, want %v", owners, tt.want)
			}
		})
	}
}

// TestSalePostStandsForRoom (#1614): a posted sale whose named workshop has a full book and does not
// skip the scroll is not dropped: it makes room.
func TestSalePostStandsForRoom(t *testing.T) {
	r := newRig(t, nil, noProject, adena(5000), scrollOf(10, scMid))
	r.workshop(shopA, 100, 5)
	r.armPost()
	if !r.pj.PostScrollSale(t0) {
		t.Fatal("no post")
	}
	r.w.Self.StorageLimits.DwarfRecipe = 1
	var e botclient.RosterEntry
	e.SetCreateItem(5)
	e.SetBook([]int32{rShirt})
	e.SetReadsDrive(true)
	r.cfg.Market.SetRoster(shopA, &e)
	r.pj.Tick(t0)
	if r.tr.Hand().ID == 0 {
		t.Fatal("dropped though the named workshop makes room for the scroll")
	}
}
