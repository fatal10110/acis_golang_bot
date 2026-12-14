package datapack

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadRecipesSample(t *testing.T) {
	got, err := LoadRecipes(filepath.Join("testdata", "xml", "recipes.xml"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[int32]Recipe{
		1: {
			ID: 1, ScrollID: 1666, Level: 1, MPCost: 30, SuccessRate: 100,
			Materials: []Ingredient{{1864, 4}, {1869, 2}}, Product: Ingredient{17, 500}, Dwarven: true, Alias: "mk_wooden_arrow",
		},
		20: {
			ID: 20, ScrollID: 1804, Level: 2, MPCost: 40, SuccessRate: 100,
			Materials: []Ingredient{{1785, 3}, {1458, 1}}, Product: Ingredient{1463, 156}, Dwarven: true, Alias: "mk_soulshot_d",
		},
		300: {
			ID: 300, ScrollID: 2141, Level: 1, MPCost: 30, SuccessRate: 100,
			Materials: []Ingredient{{1869, 5}, {1870, 5}}, Product: Ingredient{1880, 1}, Alias: "mk_steel",
		},
		// 301 needs 300's product and 300's scroll: a chain, no cycle. The
		// flag reads true in any case, as on the server.
		301: {
			ID: 301, ScrollID: 2142, Level: 2, MPCost: 40, SuccessRate: 70,
			Materials: []Ingredient{{1880, 2}, {2141, 1}}, Product: Ingredient{1888, 1}, Dwarven: true, Alias: "mk_steel_mold",
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadRecipes = %+v, want %+v", got, want)
	}
	dp, err := Load(filepath.Join("testdata", "xml"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(dp.Recipes, want) {
		t.Fatalf("Load Recipes = %+v, want %+v", dp.Recipes, want)
	}
}

// recipeXML is one <recipe> of id making product from materials.
func recipeXML(id, materials, product string) string {
	return `<recipe alias="a" id="` + id + `" material="` + materials + `" product="` + product +
		`" itemId="9` + id + `" level="1" mpConsume="1" successRate="100" isDwarven="true"/>`
}

// TestLoadRecipesViews checks what LoadRecipes adds to the server's loader:
// the walk of its table by id, the int32 views and the cycle it rejects.
func TestLoadRecipesViews(t *testing.T) {
	load := func(t *testing.T, recipes ...string) (map[int32]Recipe, error) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "recipes.xml")
		if err := os.WriteFile(path, []byte("<list>"+strings.Join(recipes, "")+"</list>"), 0o644); err != nil {
			t.Fatal(err)
		}
		return LoadRecipes(path)
	}
	got, err := load(t, recipeXML("0", "2-1", "3-1"), recipeXML("5", "2-1", "4-1"), recipeXML("65536", "2-1", "5-1"))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int32{0, 5, maxRecipeID} {
		if got[id].ID != id {
			t.Errorf("recipe %d = %+v, want it loaded", id, got[id])
		}
	}
	if len(got) != 3 {
		t.Errorf("loaded %d recipes, want 3", len(got))
	}
	for _, tt := range []struct {
		name, body, wantErr string
	}{
		{"id past the walk", recipeXML("65537", "2-1", "3-1"), "1 of 1 recipes have an id outside"},
		{"negative id", strings.Replace(recipeXML("1", "2-1", "3-1"), ` id="1"`, ` id="-1"`, 1), "1 of 1 recipes have an id outside"},
		{"count past int32", recipeXML("1", "2-2147483648", "3-1"), "material 2147483648 is past int32"},
		{"self cycle", recipeXML("7", "2-1;3-1", "3-1"), "recipes 7 -> 7"},
		{
			"cycle through others",
			recipeXML("1", "2-1", "3-1") + recipeXML("2", "3-1", "4-1") + recipeXML("3", "4-1", "2-1"),
			"recipes 1 -> 3 -> 2 -> 1",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := load(t, tt.body)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("LoadRecipes error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestRecipeCycle(t *testing.T) {
	r := func(id, product int32, materials ...int32) Recipe {
		in := make([]Ingredient, len(materials))
		for i, m := range materials {
			in[i] = Ingredient{m, 1}
		}
		return Recipe{ID: id, Product: Ingredient{product, 1}, Materials: in}
	}
	tests := []struct {
		name    string
		recipes []Recipe
		want    string
	}{
		{"none", nil, ""},
		{"chain", []Recipe{r(1, 10, 11), r(2, 11, 12), r(3, 12, 99)}, ""},
		// Two variants make item 10; one of them needs 10 back.
		{"variant loop", []Recipe{r(1, 10, 11), r(2, 10, 12), r(3, 12, 10)}, "recipes 2 -> 3 -> 2"},
		// A diamond shares a dependency: visited twice, no cycle.
		{"diamond", []Recipe{r(1, 10, 11, 12), r(2, 11, 13), r(3, 12, 13), r(4, 13, 99)}, ""},
		{"long", []Recipe{r(1, 10, 11), r(2, 11, 12), r(3, 12, 13), r(4, 13, 10)}, "recipes 1 -> 2 -> 3 -> 4 -> 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := make(map[int32]Recipe, len(tt.recipes))
			for _, x := range tt.recipes {
				m[x.ID] = x
			}
			err := recipeCycle(m)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("recipeCycle = %v, want none", err)
				}
				return
			}
			if !errors.Is(err, errRecipeCycle) || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("recipeCycle = %v, want %q", err, tt.want)
			}
		})
	}
}

// TestLoadShippedRecipes checks the reader on the shipped recipes.xml when
// BOT_DATAPACK_XML names a real data/xml directory (the server checkout's
// aCis_datapack/data/xml), and skips otherwise: the datapack is not part of
// this repository. Counts that drift fail the test, so a datapack change
// shows here before a craft planner meets it.
func TestLoadShippedRecipes(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	recipes, err := LoadRecipes(filepath.Join(dir, "recipes.xml"))
	if err != nil {
		t.Fatal(err)
	}
	yields, ownScroll := 0, 0
	makers := map[int32]int{}
	for _, r := range recipes {
		if r.Product.Count > 1 {
			yields++
		}
		makers[r.Product.ItemID]++
		for _, m := range r.Materials {
			if m.ItemID == r.ScrollID {
				ownScroll++
				break
			}
		}
	}
	variants := 0
	for _, n := range makers {
		if n > 1 {
			variants++
		}
	}
	got := [4]int{len(recipes), yields, variants, ownScroll}
	if want := [4]int{871, 42, 178, 448}; got != want {
		t.Fatalf("recipes, yields above one, products with variants, own scroll as material = %v, want %v", got, want)
	}
}
