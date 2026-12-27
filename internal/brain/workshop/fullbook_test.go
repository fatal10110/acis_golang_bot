package workshop

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// shelved puts entries of other workshops that know recipe on the board.
func shelved(reg *botclient.StoreRegistry, recipe int32, others ...int32) {
	for _, owner := range others {
		var e botclient.RosterEntry
		e.SetBook([]int32{recipe})
		reg.SetRoster(owner, &e)
	}
}

// TestBuysScrollShelf (#1614): a full book buys no scroll, and none is bought of a recipe two other
// workshops know.
func TestBuysScrollShelf(t *testing.T) {
	for _, tt := range []struct {
		name   string
		room   int32
		others []int32
		want   bool
	}{
		{name: "a place, one knower", room: 2, others: []int32{2001}, want: true},
		{name: "a full book", room: 1},
		{name: "two others know it", room: 2, others: []int32{2001, 2002}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, reg := board(t)
			r.w.Recipes.Dwarven = []int32{wsSwordRcp}
			r.w.Self.StorageLimits.DwarfRecipe = tt.room
			shelved(reg, wsHelmRcp, tt.others...)
			if got := r.ws.BuysScroll(wsHelmScroll); got != tt.want {
				t.Fatalf("BuysScroll = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestRosterSkipsShelf (#1614): the roster entry names the scrolls the shelf takes no recipe of, so
// that no seller of either brain names the workshop for one: every scroll for a full book, computed at
// once when the book or its room changed; a recipe two others came to know within demandGap.
func TestRosterSkipsShelf(t *testing.T) {
	r, reg := board(t)
	r.w.Recipes.Dwarven = []int32{wsSwordRcp}
	r.w.Self.StorageLimits.DwarfRecipe = 3
	skip := func(at time.Duration) []int32 {
		t.Helper()
		r.ws.publishRoster(t0.Add(at))
		i := slices.IndexFunc(listed(r, t0), func(e botclient.RosterEntry) bool { return e.Owner() == selfID })
		if i < 0 {
			t.Fatal("the workshop is not on the roster")
		}
		return listed(r, t0)[i].Skip()
	}
	if got := skip(0); len(got) != 0 {
		t.Fatalf("skips %v with places left, want none", got)
	}
	shelved(reg, wsHelmRcp, 2001, 2002)
	if got := skip(demandGap - time.Second); len(got) != 0 {
		t.Fatalf("skips %v within demandGap, want the last reading", got)
	}
	if got := skip(demandGap); !slices.Equal(got, []int32{wsHelmScroll}) {
		t.Fatalf("skips %v, want the helm two others know", got)
	}
	r.w.Self.StorageLimits.DwarfRecipe = 1
	all := []int32{wsSwordScroll, wsHelmScroll, wsShieldScroll}
	slices.Sort(all)
	got := skip(demandGap + time.Second)
	for _, s := range all {
		if !slices.Contains(got, s) {
			t.Fatalf("skips %v of a full book, want every scroll (%v)", got, all)
		}
	}
	r.w.Recipes.Dwarven = nil
	if got := skip(demandGap + 2*time.Second); !slices.Equal(got, []int32{wsHelmScroll}) {
		t.Fatalf("skips %v once a place is free, want the helm alone", got)
	}
}
