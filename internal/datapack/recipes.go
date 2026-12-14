package datapack

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/recipe"
)

// Recipe is one craft recipe (recipes.xml <recipe>): what a crafter with
// the recipe in its book spends to make Product.
type Recipe struct {
	ID int32
	// ScrollID is the template of the recipe item whose use writes the
	// recipe into the book (itemId).
	ScrollID int32
	// Level is the Create Item (Dwarven or Common Craft) level the recipe
	// needs.
	Level int32
	// MPCost is the MP a craft spends (mpConsume).
	MPCost int32
	// SuccessRate is the chance of a craft in percent.
	SuccessRate int32
	// Materials are consumed whole by every craft, failed ones included.
	Materials []Ingredient
	// Product is what a successful craft makes: the item and the yield.
	Product Ingredient
	// Dwarven is set for a dwarven recipe, clear for a common one.
	Dwarven bool
	Alias   string
}

// Ingredient is an item template and a count.
type Ingredient struct{ ItemID, Count int32 }

// maxRecipeID bounds the ids LoadRecipes asks the server's table for.
const maxRecipeID = 1 << 16

// LoadRecipes reads recipes.xml at path with the server's loader: every
// recipe by id, a later recipe of the same id replacing the earlier one. A
// cycle through the recipes (a recipe needing, through the products of
// others, its own product) fails the load: the server takes it, a craft
// planner cannot.
//
// The server's table is read by id only, so the ids are asked for from 0
// up; a table holding a recipe outside 0 to maxRecipeID fails the load.
func LoadRecipes(path string, opts ...sharedxml.Option) (map[int32]Recipe, error) {
	table, err := sharedxml.LoadRecipes(path, opts...)
	if err != nil {
		return nil, fmt.Errorf("datapack: %w", err)
	}
	out := make(map[int32]Recipe, table.Len())
	for id := 0; id <= maxRecipeID && len(out) < table.Len(); id++ {
		r, ok := table.Find(id)
		if !ok {
			continue
		}
		view, err := viewRecipe(r)
		if err != nil {
			return nil, fmt.Errorf("datapack: %s: recipe %d: %w", path, id, err)
		}
		out[view.ID] = view
	}
	if len(out) < table.Len() {
		return nil, fmt.Errorf("datapack: %s: %d of %d recipes have an id outside 0 to %d", path, table.Len()-len(out), table.Len(), maxRecipeID)
	}
	if err := recipeCycle(out); err != nil {
		return nil, fmt.Errorf("datapack: %s: %w", path, err)
	}
	return out, nil
}

// viewRecipe is r as bots plan with it.
func viewRecipe(r recipe.Recipe) (Recipe, error) {
	var n narrower
	ingredient := func(field string, in recipe.Ingredient) Ingredient {
		return Ingredient{ItemID: in.ItemID, Count: n.int32(field, in.Count)}
	}
	view := Recipe{
		ID:          n.int32("id", r.ID),
		ScrollID:    r.ItemID,
		Level:       n.int32("level", r.Level),
		MPCost:      n.int32("mpConsume", r.MPCost),
		SuccessRate: n.int32("successRate", r.SuccessRate),
		Materials:   make([]Ingredient, 0, len(r.Materials)),
		Product:     ingredient("product", r.Product),
		Dwarven:     r.Dwarven,
		Alias:       r.Alias,
	}
	for _, m := range r.Materials {
		view.Materials = append(view.Materials, ingredient("material", m))
	}
	return view, n.err
}

// errRecipeCycle reports recipes that need, through the products of
// others, their own product.
var errRecipeCycle = errors.New("recipe cycle")

// recipeCycle reports the first cycle over recipes, naming the recipe ids
// on it in order. A recipe depends on every recipe whose product is one of
// its materials; a material no recipe makes (a recipe scroll, a crafting
// material bought or dropped) ends the path.
func recipeCycle(recipes map[int32]Recipe) error {
	makers := make(map[int32][]int32) // product item -> recipe ids
	ids := make([]int32, 0, len(recipes))
	for id, r := range recipes {
		makers[r.Product.ItemID] = append(makers[r.Product.ItemID], id)
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, m := range makers {
		slices.Sort(m)
	}
	const (
		onPath = 1 + iota
		done
	)
	state := make(map[int32]uint8, len(recipes))
	var path []int32
	var visit func(id int32) []int32
	visit = func(id int32) []int32 {
		switch state[id] {
		case onPath:
			return append(slices.Clone(path[slices.Index(path, id):]), id)
		case done:
			return nil
		}
		state[id] = onPath
		path = append(path, id)
		for _, m := range recipes[id].Materials {
			for _, dep := range makers[m.ItemID] {
				if c := visit(dep); c != nil {
					return c
				}
			}
		}
		path = path[:len(path)-1]
		state[id] = done
		return nil
	}
	for _, id := range ids {
		if c := visit(id); c != nil {
			names := make([]string, len(c))
			for i, r := range c {
				names[i] = strconv.Itoa(int(r))
			}
			return fmt.Errorf("%w: recipes %s", errRecipeCycle, strings.Join(names, " -> "))
		}
	}
	return nil
}
