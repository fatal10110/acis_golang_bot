package datapack

import (
	"os"
	"slices"
	"testing"
)

// TestShippedHalfNeighbors guards why an all-day spot's neighbors are not read
// by the half (#1644, docs/new-brain/day-night-spots.md) on a real datapack
// (BOT_DATAPACK_XML; skips otherwise): a day or night maker's monsters reach
// only all-day spots above the class rows' bands, which end at level 75. A
// failure means the fit verdicts by half are to be measured again.
func TestShippedHalfNeighbors(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatalf("Load(%s): %v", dir, err)
	}
	// without is the all-day spots of dp with one half's makers gone.
	without := func(half Half) map[string]Spot {
		sl := &Spawnlist{}
		for _, m := range dp.Spawnlist.Makers {
			if m.half() != half {
				sl.Makers = append(sl.Makers, m)
			}
		}
		view := *dp
		view.Spawnlist = sl
		out := map[string]Spot{}
		for _, s := range view.Spots() {
			if s.Half == AllDay {
				out[s.Maker] = s
			}
		}
		return out
	}
	same := func(a, b []Neighbor) bool {
		return slices.EqualFunc(a, b, func(x, y Neighbor) bool { return x.NPCID == y.NPCID && x.Count == y.Count })
	}
	day, night := without(NightOnly), without(DayOnly)
	changed := 0
	for _, s := range dp.Spots() {
		if s.Half != AllDay {
			continue
		}
		d, n := day[s.Maker], night[s.Maker]
		if same(s.Neighbors, d.Neighbors) && same(s.Neighbors, n.Neighbors) && same(s.NeighborPrivates, d.NeighborPrivates) && same(s.NeighborPrivates, n.NeighborPrivates) {
			continue
		}
		changed++
		if s.MinLevel <= 75 {
			t.Errorf("all-day spot %s of level %d to %d has a day or night maker's monsters among its neighbors", s.Maker, s.MinLevel, s.MaxLevel)
		}
	}
	t.Logf("all-day spots with a day or night neighbor: %d", changed)
}
