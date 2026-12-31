package botclient

import (
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// scanOrderSpots is the reference of the index: the spots holding npc that
// open admits, found by reading every spot's monsters.
func scanOrderSpots(spots []datapack.Spot, npc int32, open func(int) bool) []OrderSpot {
	var out []OrderSpot
	for i := range spots {
		s := &spots[i]
		var n, c float64
		for _, mob := range s.Monsters {
			n += float64(mob.Count)
			if mob.NPCID == npc {
				c += float64(mob.Count)
			}
		}
		if c == 0 || open != nil && !open(i) {
			continue
		}
		out = append(out, OrderSpot{Spot: i, Share: c / n, Event: s.Event})
	}
	return out
}

func indexedOrderSpots(spots []datapack.Spot, npc int32, open func(int) bool) []OrderSpot {
	return orderSpots(spots, spotsByNPC(spots)[npc], open)
}

// sameOrderSpots holds that the index and the scan answer alike for every
// template of npcs: the same spots in the same order with the same shares,
// nil for none, and open asked about the same spots in the same order.
func sameOrderSpots(t *testing.T, spots []datapack.Spot, npcs []int32) {
	t.Helper()
	admits := []struct {
		name string
		open func(int) bool
	}{
		{name: "all"},
		{name: "none", open: func(int) bool { return false }},
		{name: "some", open: func(i int) bool { return i%3 != 0 }},
	}
	for _, a := range admits {
		for _, npc := range npcs {
			var asked, want []int
			record := func(into *[]int) func(int) bool {
				if a.open == nil {
					return nil
				}
				return func(i int) bool { *into = append(*into, i); return a.open(i) }
			}
			got, ref := indexedOrderSpots(spots, npc, record(&asked)), scanOrderSpots(spots, npc, record(&want))
			if !reflect.DeepEqual(got, ref) {
				t.Fatalf("open %s, template %d: index %+v, scan %+v", a.name, npc, got, ref)
			}
			if !slices.Equal(asked, want) {
				t.Fatalf("open %s, template %d: open asked about %v, the scan about %v", a.name, npc, asked, want)
			}
		}
	}
}

// spotTemplates are every template of spots, in order, and one no spot holds.
func spotTemplates(spots []datapack.Spot) []int32 {
	npcs := []int32{-1}
	for i := range spots {
		for _, mob := range spots[i].Monsters {
			npcs = append(npcs, mob.NPCID)
		}
	}
	slices.Sort(npcs)
	return slices.Compact(npcs)
}

// TestOrderSpotsShipped holds that the index answers as the scan of all spots
// does for every monster of the shipped datapack's spots (#1733).
func TestOrderSpotsShipped(t *testing.T) {
	_, spots := ordersShipped(t)
	spots[1].Event = "ssq_event"
	npcs := spotTemplates(spots)
	if len(npcs) < 100 {
		t.Fatalf("%d templates in %d spots: too few to compare", len(npcs), len(spots))
	}
	sameOrderSpots(t, spots, npcs)
}

// indexSpotsFixture holds template 1 in two spawn entries of its first spot, a
// spawn entry of no count, and templates in several spots.
func indexSpotsFixture() []datapack.Spot {
	mobs := func(pairs ...int) []datapack.Mob {
		var out []datapack.Mob
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, datapack.Mob{NPCID: int32(pairs[i]), Count: pairs[i+1]})
		}
		return out
	}
	return []datapack.Spot{
		{Maker: "a", Monsters: mobs(1, 2, 2, 1, 1, 3, 3, 0)},
		{Maker: "b", Monsters: mobs(2, 4)},
		{Maker: "c", Monsters: mobs(3, 0)},
		{Maker: "d", Monsters: mobs(3, 1, 1, 1)},
		{Maker: "e"},
	}
}

// TestOrderSpotsIndex holds the index to the scan over a fixture and, for
// another slice and another length of one slice, that no other spots' index
// is read; a spot's event is read when the order is made.
func TestOrderSpotsIndex(t *testing.T) {
	spots := indexSpotsFixture()
	npcs := spotTemplates(spots)
	sameOrderSpots(t, spots, npcs)
	want := []OrderSpot{{Spot: 0, Share: 5.0 / 6}, {Spot: 3, Share: 0.5}}
	if got := indexedOrderSpots(spots, 1, nil); !reflect.DeepEqual(got, want) {
		t.Fatalf("template 1: %+v, want %+v", got, want)
	}
	spots[3].Event = "ssq_event"
	if got := indexedOrderSpots(spots, 1, nil); got[1].Event != "ssq_event" {
		t.Errorf("an event set after the index was built is not read: %+v", got)
	}
	// The same first spot, fewer of them, and all of them again.
	sameOrderSpots(t, spots[:1], npcs)
	sameOrderSpots(t, spots, npcs)
	// Other spots of the same length.
	other := indexSpotsFixture()
	slices.Reverse(other)
	sameOrderSpots(t, other, npcs)
	if got := indexedOrderSpots(nil, 1, nil); got != nil {
		t.Errorf("no spots: %+v", got)
	}
	if got := indexedOrderSpots(spots[:0], 1, nil); got != nil {
		t.Errorf("an empty slice: %+v", got)
	}
}

// TestOrderSpotsBuildsOnce holds that one slice's index is built once, however
// many ask for it at once.
func TestOrderSpotsBuildsOnce(t *testing.T) {
	spots := indexSpotsFixture()
	got := make([]*npcSpot, 8)
	var wg sync.WaitGroup
	for i := range got {
		wg.Go(func() { got[i] = &spotsByNPC(spots)[1][0] })
	}
	wg.Wait()
	for _, p := range got {
		if p != got[0] {
			t.Fatal("one slice's index was built twice")
		}
	}
}
