package workshop

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestSpareScrollNoPingPong (#1614): a full workshop's scroll of a recipe two others know is spare
// to it, and no other full workshop buys it on the same count though it has a recipe to delete; with
// one knower the first keeps it and the other buys it.
func TestSpareScrollNoPingPong(t *testing.T) {
	for _, tt := range []struct {
		name    string
		knowers []int32
		spare   bool
	}{
		{name: "one other knows it", knowers: []int32{2001}},
		{name: "two others know it", knowers: []int32{2001, 2002}, spare: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			buyer, reg := fullBook(t, nil)
			gear := slices.Clone(buyer.w.Recipes.Dwarven)
			for _, owner := range tt.knowers {
				shelvedBook(reg, owner, append(slices.Clone(gear), wsSwordRcp))
			}
			seller, _ := board(t)
			seller.cfg.Market, seller.cfg.Stores = reg, reg
			seller.w.Recipes.Dwarven = []int32{wsHelmRcp}
			seller.w.Self.StorageLimits.DwarfRecipe = 1
			if got := seller.ws.SpareScroll(wsSwordScroll); got != tt.spare {
				t.Errorf("SpareScroll = %v, want %v", got, tt.spare)
			}
			if got := buyer.ws.BuysScroll(wsSwordScroll); got == tt.spare {
				t.Errorf("another full workshop buys it = %v, want %v", got, !tt.spare)
			}
		})
	}
}

// TestSpareScrollReadAgain (#1614): a recipe others came to know is read within demandGap, a book
// that changed at once; no workshop and a nil one have no spare scroll.
func TestSpareScrollReadAgain(t *testing.T) {
	r, reg := board(t)
	r.w.Recipes.Dwarven = []int32{wsSwordRcp}
	r.w.Self.StorageLimits.DwarfRecipe = 1
	spare := func(at time.Duration) bool {
		r.now = t0.Add(at)
		return r.ws.SpareScroll(wsHelmScroll)
	}
	if spare(0) {
		t.Fatal("spare before anyone knows the helm")
	}
	shelved(reg, wsHelmRcp, 2001, 2002)
	if spare(demandGap - time.Second) {
		t.Fatal("read again within demandGap")
	}
	if !spare(demandGap) {
		t.Fatal("not spare after demandGap")
	}
	r.w.Self.StorageLimits.DwarfRecipe = 2
	if spare(demandGap + time.Second) {
		t.Fatal("spare with a place on the page")
	}
	r.w.Recipes.Dwarven = []int32{wsHelmRcp}
	if !spare(demandGap + 2*time.Second) {
		t.Fatal("a recipe of the book is not spare")
	}
	r.cfg.Persona.Features &^= 1 << botclient.FeatureWorkshop
	if spare(demandGap + 3*time.Second) {
		t.Fatal("spare with no workshop")
	}
	var none *Workshop
	if none.SpareScroll(wsHelmScroll) {
		t.Fatal("a nil workshop has a spare scroll")
	}
}
