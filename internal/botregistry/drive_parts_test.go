package botregistry

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The part's example (#1575): Chain Mail Shirt's recipe takes eight of item 2600, which a level 40
// monster drops (30 % a roll) and a level 41 one spoils (45 %), and 40 of the Crystal D no one drops.
const (
	partItem  int32 = 2600
	partCrys  int32 = 1458
	partDrop  int32 = 20110
	partSpoil int32 = 20111
)

func partData() (*botclient.TravelMap, []datapack.Spot) { return partDataWith(nil) }

// partDataWith is partData over an edit of its datapack (nil: none).
func partDataWith(edit func(*datapack.Datapack)) (*botclient.TravelMap, []datapack.Spot) {
	cat := func(kind datapack.DropKind, chance float64) []datapack.DropCategory {
		return []datapack.DropCategory{{Kind: kind, Chance: 100, Drops: []datapack.Drop{{ItemID: partItem, Min: 1, Max: 1, Chance: chance}}}}
	}
	dp := &datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{},
		Items: map[int32]datapack.Item{
			driveShirt: {ID: driveShirt, Type: "Armor", BodyPart: "chest", Kind: "HEAVY", Grade: 3, Price: 9000, Weight: 1},
		},
		Prices: map[int32]int32{driveShirt: 9000},
		NPCs: map[int32]datapack.NPC{
			partDrop:  {ID: partDrop, Name: "Dropper", Type: "Monster", Level: 40, Drops: slices.Concat(cat(datapack.DropKindDrop, 30), []datapack.DropCategory{{Kind: datapack.DropKindDrop, Chance: 100, Drops: []datapack.Drop{{ItemID: driveScroll, Min: 1, Max: 1, Chance: 1}}}})},
			partSpoil: {ID: partSpoil, Name: "Spoiled", Type: "Monster", Level: 41, Drops: cat(datapack.DropKindSpoil, 45)},
		},
		Recipes: map[int32]datapack.Recipe{
			driveRecipe: {
				ID: driveRecipe, ScrollID: driveScroll, Level: 4, SuccessRate: 60, Dwarven: true,
				Materials: []datapack.Ingredient{{ItemID: partItem, Count: 8}, {ItemID: partCrys, Count: 40}},
				Product:   datapack.Ingredient{ItemID: driveShirt, Count: 1},
			},
		},
	}
	if edit != nil {
		edit(dp)
	}
	spots := []datapack.Spot{
		{Maker: "a", Center: datapack.Point{X: 100, Y: 200}, Z: 7, Monsters: []datapack.Mob{{NPCID: partDrop, Level: 40, Count: 3}, {NPCID: partSpoil, Level: 41, Count: 1}}},
	}
	return botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig()), spots
}

func partSource(t *testing.T) (DemandSource, *botclient.StoreRegistry) {
	t.Helper()
	tm, spots := partData()
	stores := botclient.NewStoreRegistry([]botclient.Point{{}}, tm, 5, 150)
	return DemandSource{Stores: stores, Spots: botclient.NewSpotRegistry(spots, 1), Travel: tm}, stores
}

// wantPart posts the want of the part by owner.
func wantPart(r *botclient.StoreRegistry, owner int32) {
	var w botclient.WantPiece
	w.SetItem(partItem)
	w.SetUnits(1)
	w.SetPrice(500)
	r.SetWants(owner, []botclient.WantPiece{w})
}

// TestDriveCatalogPart: the part of a recipe is its first material when no recipe makes it and no
// merchant sells it; its sources are the monsters of the spots that drop or spoil it, at the server's
// rates (a drop rolls 100 times at RateDropItems 100), the likeliest first, each with its spots.
func TestDriveCatalogPart(t *testing.T) {
	tm, spots := partData()
	for _, tt := range []struct {
		name  string
		rates botclient.DropRates
		first int32
		finds []float64
	}{
		{"the live server's", botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000}, partDrop, []float64{30, 0.45}},
		{"stock rates", botclient.DefaultDropRates(), partSpoil, []float64{0.45, 0.3}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := buildDriveCatalog(tm, spots, tt.rates)
			if len(got) != 1 || got[0].part != partItem || got[0].partCount != 8 || len(got[0].partSources) != 2 {
				t.Fatalf("catalog = %+v, want the shirt with its part and two sources", got)
			}
			s := got[0].partSources
			if s[0].NPC != tt.first || s[0].Finds != tt.finds[0] || s[1].Finds != tt.finds[1] || s[0].Spoil == s[1].Spoil || len(s[0].Spots) != 1 || s[0].Spots[0].Spot != "a" {
				t.Fatalf("part sources = %+v, want npc %d first with finds %v", s, tt.first, tt.finds)
			}
		})
	}
}

// TestDriveCatalogNoPart: a first material that a recipe makes (an intermediate) or that a merchant
// sells is no part to hunt: the recipe keeps its scroll's sources and has no part.
func TestDriveCatalogNoPart(t *testing.T) {
	for name, edit := range map[string]func(*datapack.Datapack){
		"a recipe makes it": func(dp *datapack.Datapack) {
			dp.Recipes[900] = datapack.Recipe{ID: 900, ScrollID: 9000, Level: 2, SuccessRate: 100, Product: datapack.Ingredient{ItemID: partItem, Count: 1}}
		},
		"a merchant sells it": func(dp *datapack.Datapack) {
			dp.NPCs[30001] = datapack.NPC{ID: 30001, Name: "Grocer", Type: "Merchant", Level: 1}
			dp.Spawnlist.Makers = append(dp.Spawnlist.Makers, &datapack.Maker{Spawns: []datapack.Spawn{{NPCID: 30001, Positions: []datapack.Position{{X: 100}}}}})
			dp.BuyLists = []datapack.BuyList{{ID: 1, NPCID: 30001, Products: []datapack.Product{{ItemID: partItem, Price: 10}}}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			tm, spots := partDataWith(edit)
			got := buildDriveCatalog(tm, spots, botclient.DefaultDropRates())
			if len(got) != 1 || got[0].scroll != driveScroll || got[0].part != 0 || len(got[0].partSources) != 0 {
				t.Fatalf("catalog = %+v, want the shirt with no part", got)
			}
		})
	}
}

// TestDriveReadPart: the drive hunts the part of a recipe a workshop that reads the board knows and
// wants on the board, ahead of the recipes; a recipe nobody knows, a want of a workshop that does not
// read the board and a want nobody posted give none, and the board holds the part while a reader knows
// the recipe.
func TestDriveReadPart(t *testing.T) {
	on := botparty.Drive{Bots: 3}
	tests := []struct {
		name    string
		setup   func(r *botclient.StoreRegistry)
		part    bool
		covered int
		recipes int
		board   []int32
	}{
		{name: "no workshop knows the recipe", setup: func(r *botclient.StoreRegistry) { driveRoster(r, 1); wantPart(r, 1) }, recipes: 1},
		{name: "a reader knows it and wants the part", setup: func(r *botclient.StoreRegistry) { driveRoster(r, 1, driveRecipe); driveRoster(r, 2); wantPart(r, 1) }, part: true, recipes: 2, board: []int32{partItem}},
		{name: "two know it, the recipe is done, the part is not", setup: func(r *botclient.StoreRegistry) {
			driveRoster(r, 1, driveRecipe)
			driveRoster(r, 2, driveRecipe)
			wantPart(r, 2)
		}, part: true, recipes: 1, board: []int32{partItem}},
		{name: "a reader knows it, none wants the part", setup: func(r *botclient.StoreRegistry) { driveRoster(r, 1, driveRecipe); driveRoster(r, 2) }, recipes: 1, board: []int32{partItem}},
		{name: "the want is of a workshop of the present brain", setup: func(r *botclient.StoreRegistry) {
			driveRosterOld(r, 1, driveRecipe)
			driveRoster(r, 2, driveRecipe)
			wantPart(r, 1)
		}, recipes: 0, board: []int32{partItem}},
		{name: "only the present brain knows it", setup: func(r *botclient.StoreRegistry) { driveRosterOld(r, 1, driveRecipe); driveRoster(r, 2); wantPart(r, 1) }, recipes: 1},
		{
			name: "a find is on its way", part: true, covered: 1, recipes: 1, board: []int32{partItem},
			setup: func(r *botclient.StoreRegistry) {
				driveRoster(r, 1, driveRecipe)
				driveRoster(r, 2, driveRecipe)
				wantPart(r, 1)
				if !r.ClaimWant(77, partItem, true, time.Hour, t0) {
					t.Fatal("the claim of the found part was refused")
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src, stores := partSource(t)
			tt.setup(stores)
			var d driveState
			d.read(src, on, t0)
			// The board lists the part from the first pass; its want counts once it stood partSettle.
			got := d.read(src, on, t0.Add(partSettle))
			if len(got) != tt.recipes {
				t.Fatalf("recipes = %+v, want %d", got, tt.recipes)
			}
			if tt.part {
				p := got[0]
				if !p.Part || p.Scroll != partItem || p.Recipe != driveRecipe || p.Covered != tt.covered || len(p.Sources) != 2 || p.Need() != 1-tt.covered {
					t.Fatalf("first entry = %+v, want the part, covered %d, two sources", p, tt.covered)
				}
				for _, r := range got[1:] {
					if r.Part {
						t.Fatalf("entries = %+v, want the part first and alone", got)
					}
				}
			} else if len(got) > 0 && got[0].Part {
				t.Fatalf("entries = %+v, want no part", got)
			}
			var parts []int32
			if b := stores.Drive(); b != nil {
				parts = b.Parts
				// The bots report kill times against the part's sources while the part is short.
				if tt.part && b.Watches(partDrop) != (tt.covered == 0) {
					t.Fatalf("watch = %v, want the part's sources watched only while it is short", b.Watch)
				}
			}
			if !slices.Equal(parts, tt.board) {
				t.Fatalf("board parts = %v, want %v", parts, tt.board)
			}
		})
	}
}

// TestDriveReadPartSettle: a want posted before the board listed the part never passed the market's
// readyParts, so it counts only once the board has listed the part for partSettle; a part that leaves
// the board and returns starts again.
func TestDriveReadPartSettle(t *testing.T) {
	on := botparty.Drive{Bots: 3}
	src, stores := partSource(t)
	driveRoster(stores, 1, driveRecipe)
	driveRoster(stores, 2)
	wantPart(stores, 1)
	var d driveState
	part := func(at time.Duration) bool {
		got := d.read(src, on, t0.Add(at))
		return len(got) > 0 && got[0].Part
	}
	steps := []struct {
		at   time.Duration
		want bool
		then func()
	}{
		{at: 0},
		{at: partSettle - time.Second},
		{at: partSettle, want: true},
		// The only reader stops reading the board: the part leaves it and its clock with it.
		{at: partSettle + time.Minute, want: true, then: func() { driveRosterOld(stores, 1, driveRecipe) }},
		{at: partSettle + 2*time.Minute, then: func() { driveRoster(stores, 1, driveRecipe) }},
		{at: 2*partSettle + time.Minute},
		{at: 3*partSettle + time.Minute, want: true},
	}
	for _, st := range steps {
		if got := part(st.at); got != st.want {
			t.Fatalf("at %v the part entry = %v, want %v", st.at, got, st.want)
		}
		if st.then != nil {
			st.then()
		}
	}
}

// TestDriveReadPartOnly: a recipe whose scroll no monster drops but whose part one does is a part and
// no ask: the workshops are asked for no scroll nobody can find.
func TestDriveReadPartOnly(t *testing.T) {
	tm, spots := partDataWith(func(dp *datapack.Datapack) {
		n := dp.NPCs[partDrop]
		n.Drops = n.Drops[:1]
		dp.NPCs[partDrop] = n
	})
	stores := botclient.NewStoreRegistry([]botclient.Point{{}}, tm, 5, 150)
	src := DemandSource{Stores: stores, Spots: botclient.NewSpotRegistry(spots, 1), Travel: tm}
	driveRoster(stores, 1, driveRecipe)
	driveRoster(stores, 2)
	wantPart(stores, 1)
	var d driveState
	d.read(src, botparty.Drive{Bots: 3}, t0)
	got := d.read(src, botparty.Drive{Bots: 3}, t0.Add(partSettle))
	if len(got) != 1 || !got[0].Part {
		t.Fatalf("entries = %+v, want the part alone", got)
	}
	if b := stores.Drive(); b == nil || len(b.Asks) != 0 || !b.HasPart(partItem) {
		t.Fatalf("board = %+v, want the part and no ask", b)
	}
}

// TestDriveReadPartRepublish: a board that differs only in its parts is published again, or the
// workshops would keep reading the part they no longer may ask for.
func TestDriveReadPartRepublish(t *testing.T) {
	on := botparty.Drive{Bots: 3}
	src, stores := partSource(t)
	driveRoster(stores, 1, driveRecipe)
	driveRoster(stores, 2)
	var d driveState
	d.read(src, on, t0)
	if b := stores.Drive(); b == nil || !b.HasPart(partItem) {
		t.Fatalf("board = %+v, want the part", b)
	}
	// The knower stops reading the board: the asks and the watch stay, the part goes.
	driveRosterOld(stores, 1, driveRecipe)
	d.read(src, on, t0.Add(time.Minute))
	if b := stores.Drive(); b == nil || b.HasPart(partItem) {
		t.Fatalf("board = %+v, want no part", b)
	}
}

// TestDriveCatalogUnspawnedList: a first material that only an unspawned merchant's list names
// (the Sales Cat's) is sold by nobody, so it is a part to hunt (#1640).
func TestDriveCatalogUnspawnedList(t *testing.T) {
	tm, spots := partDataWith(func(dp *datapack.Datapack) {
		dp.NPCs[31075] = datapack.NPC{ID: 31075, Name: "Sales Cat", Type: "Merchant", Level: 1}
		dp.BuyLists = []datapack.BuyList{{ID: 5720, NPCID: 31075, Products: []datapack.Product{{ItemID: partItem, Price: 10}}}}
	})
	got := buildDriveCatalog(tm, spots, botclient.DefaultDropRates())
	if len(got) != 1 || got[0].part != partItem {
		t.Fatalf("catalog = %+v, want the shirt with its part: no spawned merchant sells it", got)
	}
}
