package datapack

import (
	"path/filepath"
	"slices"
	"testing"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
)

// TestLoadShopProblems checks that the buylist, recipe and multisell
// loaders report an attribute they do not read through the channel Load
// fills Datapack.Problems with.
func TestLoadShopProblems(t *testing.T) {
	buyLists := filepath.Join(writeXMLFile(t, "buyLists.xml", `<list><buyList id="1" npcId="2" shiny="true"/></list>`), "buyLists.xml")
	recipes := filepath.Join(writeXMLFile(t, "recipes.xml", `<list><recipe id="1" material="2-1" product="3-1" itemId="4" level="1" mpConsume="1" successRate="100" isDwarven="true" alias="a" luc="1"/></list>`), "recipes.xml")
	multisells := writeXMLFile(t, "001.xml", `<list><item><ingredient id="1" count="1" charges="2"/><production id="2" count="1"/></item></list>`)

	var got []string
	report := sharedxml.OnProblem(func(p sharedxml.Problem) {
		if p.Kind == sharedxml.UnknownAttribute {
			got = append(got, filepath.Base(p.File)+" "+p.Attr)
		}
	})
	if _, err := LoadBuyLists(buyLists, nil, report); err != nil {
		t.Fatalf("LoadBuyLists: %v", err)
	}
	if _, err := LoadRecipes(recipes, report); err != nil {
		t.Fatalf("LoadRecipes: %v", err)
	}
	if _, err := LoadMultisells(multisells, report); err != nil {
		t.Fatalf("LoadMultisells: %v", err)
	}
	if want := []string{"buyLists.xml shiny", "recipes.xml luc", "001.xml charges"}; !slices.Equal(got, want) {
		t.Errorf("unknown attributes = %v, want %v", got, want)
	}
}
