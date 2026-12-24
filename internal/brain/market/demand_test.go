package market

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestDemandKept holds the customer sale's keep: an item the ledger says a buyer pays more
// for than a merchant is kept for DemandSettings.Keep from the first time it is carried and
// while the load is not slowed, by Keeps (the shop's keep reads it through the needs list),
// and still is a sale's item: keepsOwn, which saleItems asks, skips it, so the item waits for
// its customer and then is posted.
func TestDemandKept(t *testing.T) {
	r := newRig(t, nil, adena(10000), botclient.Item{ObjectID: 301, TemplateID: skinTpl, Count: 5})
	r.m.d.Now = func() time.Time { return t0 }
	if r.m.Keeps(skinTpl) {
		t.Fatal("an item no buyer pays for is kept")
	}
	if got := r.m.saleItems(); len(got) == 0 || got[0] != skinTpl {
		t.Fatalf("saleItems = %v, want the skin among them", got)
	}
	r.m.hunt.kept = map[int32]time.Time{skinTpl: t0}
	if !r.m.Keeps(skinTpl) {
		t.Fatal("an item noted for a buyer is not kept")
	}
	if r.m.keepsOwn(skinTpl) || r.m.ownKeeps {
		t.Fatalf("keepsOwn = true or the flag stayed set (%v): the kept item is not one for the customer sale", r.m.ownKeeps)
	}
	if got := r.m.saleItems(); len(got) == 0 || got[0] != skinTpl {
		t.Fatalf("saleItems = %v, want the kept skin among them", got)
	}
	r.m.d.Now = func() time.Time { return t0.Add(r.m.demandSettings().Keep) }
	if r.m.Keeps(skinTpl) {
		t.Fatal("the keep outlasts DemandSettings.Keep")
	}
}

// TestWantPieces holds a workshop's wants: the recipe scrolls it hunts at their worth, the
// drop-only materials no merchant sells at their reference price, each at most the adena past
// its tier's floor, one unit each, lowest item first.
func TestWantPieces(t *testing.T) {
	r := newRig(t, nil, adena(1005))
	r.m.d.Hooks.HuntScrolls = func() []craftplan.Target { return []craftplan.Target{{Scroll: 5000, Value: 1_000_000}} }
	r.m.d.Hooks.HuntShortfall = func() map[int32]bool { return map[int32]bool{thread: true, skinTpl: true, lesser: true} }
	if floor := r.m.floor(needs.TierWorkshop); floor != 1000 {
		t.Fatalf("the workshop tier's floor = %d, want the rig's 1000", floor)
	}
	want := map[int32]int64{skinTpl: 5, thread: 1, 5000: 5}
	got := r.m.wantPieces()
	if len(got) != len(want) {
		t.Fatalf("wants %v, want %v", got, want)
	}
	for i, w := range got {
		if p, ok := want[w.Item()]; !ok || w.Price() != p || i > 0 && got[i-1].Item() >= w.Item() {
			t.Errorf("want %d of %d at %d, want %v lowest item first", i, w.Item(), w.Price(), want)
		}
	}
}

// TestRecipeFor holds the recipe that makes a product: the lowest level, then the lowest id.
func TestRecipeFor(t *testing.T) {
	dp := datapackOf()
	dp.Recipes[9100] = datapack.Recipe{ID: 9100, Level: 1, Product: datapack.Ingredient{ItemID: chainA, Count: 1}}
	dp.Recipes[9050] = datapack.Recipe{ID: 9050, Level: 3, Product: datapack.Ingredient{ItemID: chainA, Count: 1}}
	r := newRigDP(t, dp, nil, adena(1000))
	if got := r.m.recipeFor(chainA); got != chainLow {
		t.Errorf("recipeFor = %d, want the lowest id of the lowest level (%d)", got, chainLow)
	}
	if got := r.m.recipeFor(legs); got != 0 {
		t.Errorf("recipeFor of a product no recipe makes = %d, want 0", got)
	}
}

// TestDemandClaims holds the found claim's life: a scroll found and not yet taken calls the
// sale trip (DemandFound), the trip starting marks it taken (DemandTripped), and a hunting
// claim is no call.
func TestDemandClaims(t *testing.T) {
	r := newRig(t, nil, adena(1000), botclient.Item{ObjectID: 301, TemplateID: skinTpl, Count: 2})
	if r.m.DemandFound() {
		t.Fatal("a bot with no claim has found a scroll")
	}
	r.m.hunt.claims = map[int32]demandClaim{skinTpl: {since: t0, lower: true}}
	if r.m.DemandFound() {
		t.Fatal("a hunting claim is a find")
	}
	r.m.hunt.claims[skinTpl] = demandClaim{since: t0, found: true}
	if !r.m.DemandFound() {
		t.Fatal("a found claim of a carried item does not call the sale trip")
	}
	r.m.DemandTripped(t0)
	if r.m.DemandFound() || !r.m.hunt.claims[skinTpl].tripped {
		t.Fatal("the trip starting did not take the found claim")
	}
	r.m.ReleaseWants()
	if len(r.m.hunt.claims) != 1 {
		t.Fatal("giving the spot back released a found claim, which stays for its sale")
	}
}

// TestNoHunt holds that a bot with no party hunt claims no hunt spot and looks for none, and
// that a bot with no board makes no demand tick and no buy town.
func TestNoHunt(t *testing.T) {
	r := newRig(t, nil, adena(1000))
	if r.m.ClaimHuntSpot(nil, t0) || r.m.HuntMoves(t0) || r.m.DemandHolds() {
		t.Error("a bot with no hunt claims or looks for a hunt spot")
	}
	r.m.DemandTick(t0)
	if p, ok := r.m.buyTown(t0); ok || p != (botclient.Point{}) || r.m.BuyCalled(t0) {
		t.Error("a bot with no board is called to a buy town")
	}
	if r.m.DemandWants(t0) != nil {
		t.Error("a bot with no board wants an item")
	}
}
