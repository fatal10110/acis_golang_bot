package datapack

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

// TestLoadShippedMultisells reads the real datapack's multisell lists the
// gear multisells plan with (docs/multisell.md) when BOT_DATAPACK_XML names
// its data/xml directory, and skips otherwise.
func TestLoadShippedMultisells(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	lists, err := LoadMultisells(filepath.Join(dir, "multisell"))
	if err != nil {
		t.Fatalf("LoadMultisells: %v", err)
	}
	tests := []struct {
		name       string
		applyTaxes bool
		npcs, rows int
		first      MultisellRow
	}{
		// The Blacksmith Dual Sword: two one-handed swords, Crystal D and
		// adena as a tax ingredient on an untaxed list.
		{"1001", false, 15, 60, MultisellRow{
			Ingredients: []MultisellItem{{ItemID: 123, Count: 1}, {ItemID: 123, Count: 1}, {ItemID: 1458, Count: 145}, {ItemID: 57, Count: 94250, TaxIngredient: true}},
			Products:    []MultisellItem{{ItemID: 2516, Count: 1}},
		}},
		// The Seven Signs priests' list.
		{"500", true, 22, 34, MultisellRow{
			Ingredients: []MultisellItem{{ItemID: 5575, Count: 1080}, {ItemID: 57, Count: 900, TaxIngredient: true}},
			Products:    []MultisellItem{{ItemID: 1539, Count: 1}},
		}},
		// The level 40-45 shadow weapons: adena plus adena as the tax
		// ingredient.
		{"319463001", true, 13, 9, MultisellRow{
			Ingredients: []MultisellItem{{ItemID: 57, Count: 87600}, {ItemID: 57, Count: 87600, TaxIngredient: true}},
			Products:    []MultisellItem{{ItemID: 8837, Count: 1}},
		}},
		// Galladucci's luxury C weapons: crystals only, no adena.
		{"300974001", false, 1, 15, MultisellRow{
			Ingredients: []MultisellItem{{ItemID: 1459, Count: 573}, {ItemID: 1458, Count: 2865}},
			Products:    []MultisellItem{{ItemID: 71, Count: 1}},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := slices.IndexFunc(lists, func(m Multisell) bool { return m.Name == tt.name })
			if i < 0 {
				t.Fatalf("list %s not loaded", tt.name)
			}
			m := lists[i]
			if m.ApplyTaxes != tt.applyTaxes || len(m.NPCs) != tt.npcs || len(m.Rows) != tt.rows {
				t.Fatalf("list %s: applyTaxes %v, %d npcs, %d rows; want %v, %d, %d",
					tt.name, m.ApplyTaxes, len(m.NPCs), len(m.Rows), tt.applyTaxes, tt.npcs, tt.rows)
			}
			if !reflect.DeepEqual(m.Rows[0], tt.first) {
				t.Errorf("list %s row 1 = %+v, want %+v", tt.name, m.Rows[0], tt.first)
			}
		})
	}
}

func TestLoadPageBypasses(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "merchant"), 0o700); err != nil {
		t.Fatal(err)
	}
	page := `<html><body>Trader:<br>
<a action="bypass -h npc_%objectId%_Buy 25">Buy</a>
<a action="bypass npc_%objectId%_Multisell_Shadow">Shadow weapons</a>
<a action="bypass -h npc_%objectId%_Link common/duals_01.htm ">Duals</a>
<a action="bypass -h npc_%objectId%_">Nothing</a>
<a action="bypass -h Quest 1">Not a dialog link</a>
</body></html>`
	if err := os.WriteFile(filepath.Join(dir, "merchant", "30084.htm"), []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPageBypasses(dir, "merchant/30084.htm")
	if err != nil {
		t.Fatalf("LoadPageBypasses: %v", err)
	}
	if want := []string{"Buy 25", "Multisell_Shadow", "Link common/duals_01.htm"}; !reflect.DeepEqual(got, want) {
		t.Errorf("LoadPageBypasses = %q, want %q", got, want)
	}
	if _, err := LoadPageBypasses(dir, "merchant/30085.htm"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing page err = %v, want fs.ErrNotExist", err)
	}
	if _, err := LoadPageBypasses(dir, "../merchant/30084.htm"); err == nil {
		t.Error("a page climbing out with .. loaded")
	}
}

// TestLoadShippedPageBypasses reads the real datapack's pages the multisell
// sources are reached through when BOT_DATAPACK_XML names its data/xml
// directory, and skips otherwise.
func TestLoadShippedPageBypasses(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	html := filepath.Join(dir, "..", "html")
	tests := []struct{ page, want string }{
		{"merchant/30084.htm", "Multisell_Shadow"},
		{"default/30283.htm", "Link common/duals_01.htm"},
		{"common/duals_01.htm", "multisell 1001"},
		{"common/shadow_item_mi_c.htm", "multisell 319463001"},
	}
	for _, tt := range tests {
		got, err := LoadPageBypasses(html, tt.page)
		if err != nil {
			t.Fatalf("LoadPageBypasses(%s): %v", tt.page, err)
		}
		if !slices.Contains(got, tt.want) {
			t.Errorf("%s links %q, want %q among them", tt.page, got, tt.want)
		}
	}
}
