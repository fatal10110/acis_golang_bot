package market

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// The wants of a full book (#1614): chainTop fills the one place of the dwarven page, chainLow and
// chainMid are the recipes of the scrolls.

// knownBy puts entries of other workshops whose book holds recipe on reg's roster.
func knownBy(reg *botclient.StoreRegistry, recipe int32, others ...int32) {
	for _, owner := range others {
		var e botclient.RosterEntry
		e.SetBook([]int32{recipe})
		reg.SetRoster(owner, &e)
	}
}

// TestFullBookPostsNoScroll: a workshop with no place for a recipe posts no want of its scroll, hunted,
// assigned by the drive or left over from its plan; nor one of a recipe two other workshops know.
func TestFullBookPostsNoScroll(t *testing.T) {
	for _, tt := range []struct {
		name   string
		room   int32
		others []int32
		want   []int32
	}{
		{name: "a place left", room: 2, others: []int32{selfID + 1}, want: []int32{driveA, driveB, driveC}},
		{name: "a full book", room: 1},
		// The drive's board is a pass old: it still asks for the recipe two now know. The chain's is an
		// intermediate the top needs.
		{name: "two others know the recipe", room: 2, others: []int32{selfID + 1, selfID + 2}, want: []int32{driveC}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := driveRig(t, map[int32][]int32{selfID: {chainTop}}, &botclient.DriveBoard{Asks: []botclient.DriveAsk{{Scroll: driveB, Recipe: chainLow, Level: 4, Workshops: 1, Worth: 1000}}})
			r.w.Self.StorageLimits.DwarfRecipe = tt.room
			r.w.Recipes.Dwarven = []int32{chainTop}
			knownBy(r.cfg.Market, chainLow, tt.others...)
			// The hunt's scroll, the drive's assigned one (no target of the hunt's) and the plan's chain.
			r.m.d.Hooks.HuntScrolls = func() []craftplan.Target {
				return []craftplan.Target{{Scroll: driveA, Recipe: chainLow, Value: 1000}}
			}
			r.m.buys.chain, r.m.buys.chainRecipe = scrollRow(driveC, 1000), chainMid
			if got := wanted(r); !slices.Equal(got, tt.want) {
				t.Fatalf("wants = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestDrivePassesOverFullBook: the drive's ask goes to the next workshop with a place, not to one
// whose dwarven page is full and which skips the scroll (nothing in its book may be deleted). A full
// one that does not skip it keeps its ask: it deletes a recipe for it (#1614).
func TestDrivePassesOverFullBook(t *testing.T) {
	for _, tt := range []struct {
		name  string
		first []int32
		skips []int32
		want  []int32
	}{
		{name: "the first has a place: its ask", want: nil},
		{name: "the first is full: the next's", first: []int32{chainTop}, skips: []int32{driveA}, want: []int32{driveA}},
		{name: "the first is full and takes it: its ask", first: []int32{chainTop}, want: nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			books := map[int32][]int32{selfID - 1: tt.first, selfID: nil}
			r := driveRig(t, books, &botclient.DriveBoard{Asks: []botclient.DriveAsk{{Scroll: driveA, Recipe: chainLow, Level: 4, Workshops: 1}}})
			if tt.skips != nil {
				var e botclient.RosterEntry
				e.SetCreateItem(4)
				e.SetReadsDrive(true)
				e.SetBook(tt.first)
				e.SetSkip(tt.skips)
				r.cfg.Market.SetRoster(selfID-1, &e)
			}
			r.w.Self.StorageLimits.DwarfRecipe = 1
			r.m.d.Hooks.HuntScrolls = func() []craftplan.Target {
				return []craftplan.Target{{Scroll: driveA, Recipe: chainLow, Value: 1000}}
			}
			if got := wanted(r); !slices.Equal(got, tt.want) {
				t.Fatalf("wants = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestPlanNoScrollEnoughKnow: the errand buys no scroll of a recipe two other workshops know.
func TestPlanNoScrollEnoughKnow(t *testing.T) {
	const scroll int32 = 9100
	for _, tt := range []struct {
		name   string
		others []int32
		want   bool
	}{
		{name: "one knower", others: []int32{selfID + 1}, want: true},
		{name: "two knowers", others: []int32{selfID + 1, selfID + 2}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dp := datapackOf()
			rc := dp.Recipes[chainTop]
			rc.ScrollID = scroll
			dp.Recipes[chainTop], dp.Prices = rc, map[int32]int32{shirt: 2000, scroll: 500}
			r := newRigDP(t, dp, func(p *botclient.Persona) {
				p.Features |= 1 << botclient.FeatureWorkshop
				p.Workshop.TownMax = time.Hour
				p.Spots.RecipeValueMax = 700
			}, adena(1_000_000))
			r.useWarehouse()
			r.know()
			r.w.Skills[172] = botclient.KnownSkill{ID: 172, Level: 4}
			r.m.d.Hooks.WorkshopGear = func() map[int32]int64 { return map[int32]int64{shirt: 1} }
			reg := botclient.NewStoreRegistry([]Point{{}}, r.tm, 5, 150)
			r.cfg.Market = reg
			knownBy(reg, chainTop, tt.others...)
			r.m.planWorkshopWants(t0)
			got := slices.ContainsFunc(r.m.buys.scrolls, func(w needs.Want) bool { return w.Item == scroll })
			if got != tt.want {
				t.Fatalf("scroll wants %+v, want the top's: %v", r.m.buys.scrolls, tt.want)
			}
		})
	}
}
