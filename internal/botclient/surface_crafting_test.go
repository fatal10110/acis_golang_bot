package botclient

import (
	"maps"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestCraftingSurface holds the wrappers the new brain's crafting package reads to what
// they wrap: the cap, the craft order's words, the chat log's Total and the cycle end the
// link keeps.
func TestCraftingSurface(t *testing.T) {
	if CraftCommandCap != craftCommandCap {
		t.Errorf("CraftCommandCap = %d, want %d", CraftCommandCap, craftCommandCap)
	}
	if CraftMaxCount != craftMaxCount {
		t.Errorf("CraftMaxCount = %d, want %d", CraftMaxCount, craftMaxCount)
	}
	c := parseCraft([]string{"Steel", "12"})
	if c.Item() != "Steel" || c.Count() != 12 {
		t.Errorf("parseCraft = %q x%d, want Steel x12", c.Item(), c.Count())
	}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	p := &ChatPolicy{Total: 2, Window: time.Hour}
	l := NewChatLog()
	if l.Full(now, p) {
		t.Fatal("an empty chat log is full")
	}
	l.Count(now, p)
	l.Count(now, p)
	if !l.Full(now, p) || l.Full(now.Add(2*time.Hour), p) {
		t.Errorf("Total 2 within the window: full %v, after it %v; want true and false", l.Full(now, p), l.Full(now.Add(2*time.Hour), p))
	}
	e := NewCraftEnded(CraftCycleEnd{At: now, Outcome: CraftCycleTripped}, now.Add(time.Minute))
	if e.Last().Outcome != CraftCycleTripped || !e.HoldUntil().Equal(now.Add(time.Minute)) {
		t.Errorf("CraftEnded = %+v", e)
	}
	var link botLink
	link.SetCrafter(e)
	if got := link.Crafter(); got != e {
		t.Errorf("link kept %+v, want %+v", got, e)
	}
}

// TestCrystalSurface holds the wrappers the new brain's crafting and clan packages read to
// what they wrap: the crystal yield's words, the buy-back test and the shot ore helpers.
func TestCrystalSurface(t *testing.T) {
	y := crystalYield{grade: 2, crystal: crystalItem(2), count: 7}
	if y.Grade() != 2 || y.Crystal() != crystalItem(2) || y.Count() != 7 {
		t.Errorf("crystalYield = grade %d crystal %d count %d, want 2, %d, 7", y.Grade(), y.Crystal(), y.Count(), crystalItem(2))
	}
	for _, c := range []struct {
		price, ref int32
		want       bool
	}{{0, 100, false}, {50, 100, false}, {51, 100, true}} {
		if got := OverBuyBack(c.price, c.ref); got != c.want {
			t.Errorf("OverBuyBack(%d, %d) = %v, want %v", c.price, c.ref, got, c.want)
		}
	}
	const shot, ore, crystal = 1463, 1864, 1458
	low := datapack.Recipe{ID: 7, Product: datapack.Ingredient{ItemID: shot, Count: 100}, Materials: []datapack.Ingredient{{ItemID: ore, Count: 3}, {ItemID: crystal, Count: 1}}}
	high := low
	high.ID = 9
	recipes := map[int32]datapack.Recipe{9: high, 7: low}
	if r, ok := ShotRecipe(recipes, shot); !ok || r.ID != 7 {
		t.Errorf("ShotRecipe = %d %v, want the lowest id, 7", r.ID, ok)
	}
	if _, ok := ShotRecipe(recipes, 1); ok {
		t.Error("ShotRecipe found a recipe for an item none makes")
	}
	if !IsCrystal(crystal) || IsCrystal(ore) {
		t.Errorf("IsCrystal(crystal) = %v, IsCrystal(ore) = %v, want true and false", IsCrystal(crystal), IsCrystal(ore))
	}
	if got := ShotOre(low, 150); !maps.Equal(got, map[int32]int64{ore: 6}) {
		t.Errorf("ShotOre(150) = %v, want 2 crafts of 3 ore and no crystal", got)
	}
	if got := OreShots(low, map[int32]int64{ore: 7}); got != 200 {
		t.Errorf("OreShots(7 ore) = %d, want 2 crafts, 200", got)
	}
	w, _ := NewWorld(Self{ObjectID: 1, Name: "Bot"}, time.Now())
	supply := ShotOreSupply(recipes, func(*World) map[int32]int64 { return map[int32]int64{shot: 250, 5: 10} })
	if got := supply(w); !maps.Equal(got, map[int32]int32{ore: 9}) {
		t.Errorf("ShotOreSupply = %v, want 3 crafts of 3 ore, the shot with no recipe left out", got)
	}
}
