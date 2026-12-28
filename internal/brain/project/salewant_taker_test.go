package project

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// takerCommon is a recipe of the common page in a taker rig, takerScroll the scroll that teaches
// takerTaught, another of that page.
const (
	takerCommon = int32(8100)
	takerTaught = int32(8101)
	takerScroll = int32(9100)
)

// takerRig is a rig holding the Mid scroll, with 60 more dwarven recipes (8000 on) and one common one,
// and the dwarven ones' ids.
func takerRig(t *testing.T) (*rig, []int32) {
	t.Helper()
	dp := datapackOf()
	var dwarven []int32
	for id := range int32(60) {
		dp.Recipes[8000+id] = datapack.Recipe{ID: 8000 + id, Level: 1, SuccessRate: 100, Dwarven: true}
		dwarven = append(dwarven, 8000+id)
	}
	dp.Recipes[takerCommon] = datapack.Recipe{ID: takerCommon, Level: 1, SuccessRate: 100}
	dp.Recipes[takerTaught] = datapack.Recipe{ID: takerTaught, ScrollID: takerScroll, Level: 1, SuccessRate: 100, Product: datapack.Ingredient{ItemID: shirt, Count: 1}}
	dp.Items[takerScroll] = datapack.Item{ID: takerScroll, Price: 40000, Weight: 1}
	dp.Prices[takerScroll] = 40000
	return newRigDP(t, dp, nil, nil, adena(5000), scrollOf(10, scMid)), dwarven
}

// TestWantedSeesAFullBook is that a change of a workshop's book, and of a recipe page's room, is seen
// on the next reading, though the pages of a book are counted once (#1613): a full page takes no scroll
// (#1614).
func TestWantedSeesAFullBook(t *testing.T) {
	r, dwarven := takerRig(t)
	const away = int32(0x7003)
	now := at(time.Minute)
	r.board().SetWants(away, []botclient.WantPiece{want(scMid, 55000)})
	read := func(step string, wanted bool) {
		t.Helper()
		now = now.Add(wantedEvery)
		r.pj.saleTick(now)
		if got := r.pj.Wanted(scMid); got != wanted {
			t.Fatalf("%s: Wanted = %v, want %v", step, got, wanted)
		}
	}
	room := func(n int32) {
		r.w.Apply(botclient.ExStorageMaxCount{DwarfRecipe: n, CommonRecipe: 50}, now)
	}

	r.rosterOf(away, 0, 5, dwarven[:49], nil)
	read("a place left", true)
	r.rosterOf(away, 0, 5, dwarven[:50], nil)
	read("the last place filled", false)
	// The same length, one recipe of the common page in place of a dwarven one.
	r.rosterOf(away, 0, 5, append(slices.Clone(dwarven[:49]), takerCommon), nil)
	read("a recipe moved to the other page", true)
	r.rosterOf(away, 0, 5, dwarven[:50], nil)
	read("full again", false)
	// The board stands still from here: the room alone changes.
	room(60)
	read("more room on a page", true)
	room(50)
	read("the room taken back", false)
}

// TestWantedSeesTheCommonPageRoom is that the common page's room, changed alone on a still board, is
// seen on the next reading of a common recipe's scroll (#1613).
func TestWantedSeesTheCommonPageRoom(t *testing.T) {
	r, _ := takerRig(t)
	const away = int32(0x7003)
	r.carry(adena(5000), scrollOf(11, takerScroll))
	r.board().SetWants(away, []botclient.WantPiece{want(takerScroll, 55000)})
	r.rosterOf(away, 0, 5, []int32{takerCommon}, nil)
	now := at(time.Minute)
	version := r.boardVersion(now)
	for i, step := range []struct {
		common int32
		wanted bool
	}{{common: 2, wanted: true}, {common: 1}, {common: 2, wanted: true}} {
		r.w.Apply(botclient.ExStorageMaxCount{DwarfRecipe: 50, CommonRecipe: step.common}, now)
		now = now.Add(wantedEvery)
		r.pj.saleTick(now)
		if got := r.pj.Wanted(takerScroll); got != step.wanted {
			t.Fatalf("step %d: Wanted = %v, want %v", i, got, step.wanted)
		}
	}
	if r.boardVersion(now) != version {
		t.Fatal("the board moved")
	}
}

// TestSaleCountsEachRecipePage is that a scroll of a common recipe asks the common page's room of a
// book, not the dwarven one's.
func TestSaleCountsEachRecipePage(t *testing.T) {
	r, _ := takerRig(t)
	const away = int32(0x7003)
	r.board()
	r.rosterOf(away, 0, 5, []int32{takerCommon}, nil)
	for i, step := range []struct {
		common int32
		named  bool
	}{{common: 2, named: true}, {common: 1}, {common: 2, named: true}} {
		r.w.Apply(botclient.ExStorageMaxCount{DwarfRecipe: 50, CommonRecipe: step.common}, at(time.Minute))
		if owners, _ := r.pj.saleOwners(takerScroll, 0, at(time.Minute)); (len(owners) > 0) != step.named {
			t.Fatalf("step %d: owners %v, named %v wanted", i, owners, step.named)
		}
	}
}

// TestWantedAsksTheWantingWorkshops is that a scroll is wanted only when a workshop that wants it may
// buy it, however many others may (#1613): only the wanting ones are asked.
func TestWantedAsksTheWantingWorkshops(t *testing.T) {
	r, dwarven := takerRig(t)
	const asker, other = int32(0x7003), int32(0x7004)
	r.board().SetWants(asker, []botclient.WantPiece{want(scMid, 55000)})
	r.rosterOf(asker, 0, 5, dwarven[:50], nil)
	r.rosterOf(other, 0, 5, nil, nil)
	r.pj.saleTick(at(time.Minute))
	if owners, _ := r.pj.saleOwners(scMid, 0, at(time.Minute)); !slices.Equal(owners, []int32{other}) {
		t.Fatalf("owners = %v, want the other workshop", owners)
	}
	if r.pj.Wanted(scMid) {
		t.Fatal("wanted, though the workshop that wants it has no place for it")
	}
}

// TestSaleSeesAWorkshopMoveTown is that a workshop that moved to another town is named by the next post
// there and no longer in the town it left, the scroll wanted all the while.
func TestSaleSeesAWorkshopMoveTown(t *testing.T) {
	r, _ := takerRig(t)
	const away = int32(0x7003)
	now := at(time.Minute)
	r.board().SetWants(away, []botclient.WantPiece{want(scMid, 55000)})
	for i, town := range []int{0, 1} {
		r.rosterOf(away, town, 5, nil, nil)
		now = now.Add(wantedEvery)
		r.pj.saleTick(now)
		if !r.pj.Wanted(scMid) {
			t.Fatalf("move %d: not wanted", i)
		}
		for _, other := range []int{0, 1} {
			if got := len(r.pj.offer(scMid, other, now).owners) > 0; got != (other == town) {
				t.Fatalf("in town %d, the workshop in town %d: named %v", other, town, got)
			}
		}
	}
}
