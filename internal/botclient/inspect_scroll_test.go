package botclient

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// scrollNPCs are the scroll source fixture's monsters: an ogre that is
// spoiled of the sword's scroll at 0.5 %, a ghoul that drops it from two
// categories at 0.05 % in all, and an imp that drops only ore.
var scrollNPCs = map[int32]datapack.NPC{
	1: {Name: "Ogre", Level: 38, Drops: []datapack.DropCategory{{Kind: datapack.DropKindSpoil, Chance: 100, Drops: []datapack.Drop{{ItemID: wsSwordScroll, Min: 1, Max: 1, Chance: 0.5}}}}},
	2: {Name: "Ghoul", Level: 42, Drops: []datapack.DropCategory{
		{Kind: datapack.DropKindDrop, Chance: 50, Drops: []datapack.Drop{{ItemID: wsSwordScroll, Min: 1, Max: 1, Chance: 0.06}}},
		{Kind: datapack.DropKindDrop, Chance: 100, Drops: []datapack.Drop{{ItemID: wsSwordScroll, Min: 1, Max: 1, Chance: 0.02}}},
	}},
	3: {Name: "Imp", Level: 40, Drops: []datapack.DropCategory{{Kind: datapack.DropKindDrop, Chance: 100, Drops: []datapack.Drop{{ItemID: wsOre, Min: 1, Max: 1, Chance: 10}}}}},
}

// TestIndexScrollSources checks the scroll sources of the workshop inspect
// (#901): per template and kind, the categories' chances summed in percent
// a kill, the likeliest first, items no recipe's scroll left out.
func TestIndexScrollSources(t *testing.T) {
	got := indexScrollSources(scrollNPCs, wsRecipes)
	if len(got) != 1 {
		t.Fatalf("index %v, want the sword's scroll alone", got)
	}
	want := []ScrollSource{{NPC: 1, Name: "Ogre", Level: 38, Chance: 0.5, Spoil: true}, {NPC: 2, Name: "Ghoul", Level: 42, Chance: 0.05}}
	ss := got[wsSwordScroll]
	if len(ss) != len(want) {
		t.Fatalf("sources %+v, want %+v", ss, want)
	}
	for i := range want {
		g, w := ss[i], want[i]
		if g.NPC != w.NPC || g.Name != w.Name || g.Level != w.Level || g.Spoil != w.Spoil || math.Abs(g.Chance-w.Chance) > 1e-9 {
			t.Fatalf("source %d = %+v, want %+v", i, g, w)
		}
	}
}

// TestWorkshopInspectScrolls checks the workshop inspect's book state
// (#901): an empty book farms, and each target not learned lists its
// scroll's sources; a learned target lists none, and the book with it no
// longer farms. The clone shares no source slice.
func TestWorkshopInspectScrolls(t *testing.T) {
	b := newWorkshopBrain(t, time.Hour, time.Hour)
	b.cfg.Travel.scrollSources = indexScrollSources(scrollNPCs, wsRecipes)
	b.world.Recipes.Dwarven = nil
	now := at(time.Second)
	w, ok := b.workshopInspection(now)
	if !ok || !w.Farms || w.Dwarven != 0 {
		t.Fatalf("inspection %+v ok %v, want an empty book that farms", w, ok)
	}
	sources := func(w WorkshopInspection) map[int32][]ScrollSource {
		out := make(map[int32][]ScrollSource)
		for _, tg := range w.Targets {
			out[tg.Product] = tg.Sources
		}
		return out
	}
	got := sources(w)
	if len(got) != 2 || len(got[wsSword]) != 2 || got[wsSword][0].NPC != 1 || got[wsHelm] != nil {
		t.Fatalf("targets' sources %+v, want the sword's two and none for the helm", got)
	}
	c := w.clone()
	for i := range c.Targets {
		if c.Targets[i].Product == wsSword {
			c.Targets[i].Sources[0].NPC = 99
		}
	}
	if got := sources(w)[wsSword]; got[0].NPC != 1 {
		t.Fatalf("original sources %+v after the clone's edit: the clone shares a source slice", got)
	}

	b.world.Recipes.Dwarven = []int32{wsSwordRcp}
	w, _ = b.workshopInspection(now)
	if w.Farms || w.Dwarven != 1 || sources(w)[wsSword] != nil {
		t.Fatalf("sword learned: inspection %+v, want no farm and no sources for the sword", w)
	}
}
