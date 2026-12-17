package botclient

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// writeHTMLPages writes pages, by path under the html directory, into a
// temporary html directory and returns it.
func writeHTMLPages(t *testing.T, pages map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for page, body := range pages {
		path := filepath.Join(dir, filepath.FromSlash(page))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// links is an html page whose dialog links send cmds.
func links(cmds ...string) string {
	page := "<html><body>"
	for _, cmd := range cmds {
		page += `<a action="bypass -h npc_%objectId%_` + cmd + `">x</a><br>`
	}
	return page + "</body></html>"
}

// reached is a multisell reach in a test's terms.
type reached struct {
	npc      int32
	bypasses []string
	min, max int
}

func reachedOf(rs []MultisellReach) []reached {
	out := make([]reached, 0, len(rs))
	for _, r := range rs {
		out = append(out, reached{r.npc, r.bypasses, r.minLevel, r.maxLevel})
	}
	return out
}

func TestIndexMultisells(t *testing.T) {
	const (
		shadowMerchant = 30084 // Multisell_Shadow, then the level band's page
		blacksmith     = 30283 // Folk: default page, Link, multisell
		chatMerchant   = 30097 // Chat 1, then multisell
		bareFolk       = 30307 // Folk without a default page: npcdefault.htm
		noLink         = 30178 // on the list, page without the link
		unspawned      = 31126 // links the list, never spawned
		eventOnly      = 31127 // links the list, spawned only by an event
		notListed      = 30085 // links the list, not on it
		excTrainer     = 30298 // exc_multisell only
		capitalFolk    = 30300 // "Multisell 1001" at a non-merchant
		priest         = 31092 // type without a modeled first page
		deepMerchant   = 30086 // lists three and four commands deep
	)
	html := writeHTMLPages(t, map[string]string{
		"merchant/30084.htm":              links("Buy 25", "Multisell_Shadow", "Sell"),
		"common/shadow_item-lowlevel.htm": "<html><body>Too young.</body></html>",
		"common/shadow_item_mi_c.htm":     links("multisell shadow_mi"),
		"common/shadow_item_hi_c.htm":     links("multisell shadow_hi"),
		"common/shadow_item_b.htm":        links("multisell shadow_b"),
		"default/30283.htm":               links("Link common/duals_01.htm", "Quest"),
		"common/duals_01.htm":             links("multisell duals"),
		"merchant/30097.htm":              links("Chat 1"),
		"merchant/30097-1.htm":            links("multisell luxury", "multisell duals"),
		"npcdefault.htm":                  links("Quest"),
		"merchant/30178.htm":              links("Buy 47", "Sell"),
		"merchant/31126.htm":              links("multisell duals"),
		"merchant/31127.htm":              links("multisell duals"),
		"merchant/30085.htm":              links("multisell duals"),
		"trainer/30298.htm":               links("exc_multisell duals"),
		"default/30300.htm":               links("Multisell duals"),
		"default/31092.htm":               links("multisell priest"),
		"merchant/30086.htm":              links("Link common/deep_1.htm"),
		"common/deep_1.htm":               links("Link common/deep_2.htm"),
		"common/deep_2.htm":               links("multisell near", "Link common/deep_3.htm"),
		"common/deep_3.htm":               links("multisell far"),
	})
	npcs := map[int32]datapack.NPC{
		shadowMerchant: {ID: shadowMerchant, Type: "Merchant"},
		blacksmith:     {ID: blacksmith, Type: "Folk"},
		chatMerchant:   {ID: chatMerchant, Type: "Merchant"},
		bareFolk:       {ID: bareFolk, Type: "Folk"},
		noLink:         {ID: noLink, Type: "Merchant"},
		unspawned:      {ID: unspawned, Type: "Merchant"},
		eventOnly:      {ID: eventOnly, Type: "Merchant"},
		notListed:      {ID: notListed, Type: "Merchant"},
		excTrainer:     {ID: excTrainer, Type: "Trainer"},
		capitalFolk:    {ID: capitalFolk, Type: "Folk"},
		priest:         {ID: priest, Type: "SignsPriest"},
		deepMerchant:   {ID: deepMerchant, Type: "Merchant"},
	}
	spawn := func(id int32) datapack.Spawn {
		return datapack.Spawn{NPCID: id, Total: 1, Positions: []datapack.Position{{X: id}}}
	}
	everyone := []int32{shadowMerchant, blacksmith, chatMerchant, bareFolk, noLink, unspawned, eventOnly, notListed, excTrainer, capitalFolk}
	row := func(product int32) datapack.MultisellRow {
		return datapack.MultisellRow{
			Ingredients: []datapack.MultisellItem{{ItemID: 57, Count: 100}, {ItemID: 57, Count: 100, TaxIngredient: true}},
			Products:    []datapack.MultisellItem{{ItemID: product, Count: 1}},
		}
	}
	dp := &datapack.Datapack{
		NPCs: npcs,
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{
			{Name: "town", Spawns: []datapack.Spawn{
				spawn(shadowMerchant), spawn(blacksmith), spawn(chatMerchant), spawn(bareFolk), spawn(noLink),
				spawn(notListed), spawn(excTrainer), spawn(capitalFolk), spawn(priest), spawn(deepMerchant),
			}},
			{Name: "seal", Event: "ssq_event", Spawns: []datapack.Spawn{spawn(eventOnly)}},
		}},
		Multisells: []datapack.Multisell{
			{Name: "duals", NPCs: slices.DeleteFunc(slices.Clone(everyone), func(id int32) bool { return id == notListed }), Rows: []datapack.MultisellRow{row(2516), row(2517)}},
			{Name: "shadow_mi", ApplyTaxes: true, NPCs: []int32{shadowMerchant, noLink}, Rows: []datapack.MultisellRow{row(8837)}},
			{Name: "shadow_hi", ApplyTaxes: true, NPCs: []int32{shadowMerchant}, Rows: []datapack.MultisellRow{row(8838)}},
			{Name: "shadow_b", ApplyTaxes: true, NPCs: []int32{shadowMerchant}, Rows: []datapack.MultisellRow{row(8839)}},
			{Name: "luxury", NPCs: []int32{chatMerchant}, Rows: []datapack.MultisellRow{row(2516), row(71)}},
			{Name: "nobody", NPCs: []int32{noLink, unspawned}, Rows: []datapack.MultisellRow{row(72)}},
			{Name: "anyone", Rows: []datapack.MultisellRow{row(73)}},
			{Name: "priest", NPCs: []int32{priest}, Rows: []datapack.MultisellRow{row(74)}},
			{Name: "near", NPCs: []int32{deepMerchant}, Rows: []datapack.MultisellRow{row(75)}},
			{Name: "far", NPCs: []int32{deepMerchant}, Rows: []datapack.MultisellRow{row(76)}},
		},
		HTML: loadHTML(t, html),
	}
	m := NewTravelMap(dp, DefaultSupplyConfig())
	type source struct {
		list       string
		id         int32
		applyTaxes bool
		entry      int
		reach      []reached
	}
	dualsReach := []reached{
		{chatMerchant, []string{"Chat 1", "multisell duals"}, 0, 0},
		{blacksmith, []string{"Link common/duals_01.htm", "multisell duals"}, 0, 0},
	}
	tests := []struct {
		name    string
		product int32
		want    []source
	}{
		{"Link step and Chat step", 2517, []source{{"duals", botwire.MultiSellListID("duals"), false, 1, dualsReach}}},
		{"two lists, file order", 2516, []source{
			{"duals", botwire.MultiSellListID("duals"), false, 0, dualsReach},
			{"luxury", botwire.MultiSellListID("luxury"), false, 0, []reached{{chatMerchant, []string{"Chat 1", "multisell luxury"}, 0, 0}}},
		}},
		{"Multisell_Shadow 40-45", 8837, []source{{"shadow_mi", botwire.MultiSellListID("shadow_mi"), true, 0, []reached{{shadowMerchant, []string{"Multisell_Shadow", "multisell shadow_mi"}, 40, 45}}}}},
		{"Multisell_Shadow 46-51", 8838, []source{{"shadow_hi", botwire.MultiSellListID("shadow_hi"), true, 0, []reached{{shadowMerchant, []string{"Multisell_Shadow", "multisell shadow_hi"}, 46, 51}}}}},
		{"Multisell_Shadow 52 on", 8839, []source{{"shadow_b", botwire.MultiSellListID("shadow_b"), true, 0, []reached{{shadowMerchant, []string{"Multisell_Shadow", "multisell shadow_b"}, 52, 0}}}}},
		{"no page links it", 72, nil},
		{"list naming no NPC", 73, nil},
		{"NPC type without a modeled page", 74, nil},
		{"three commands deep", 75, []source{{"near", botwire.MultiSellListID("near"), false, 0, []reached{{deepMerchant, []string{"Link common/deep_1.htm", "Link common/deep_2.htm", "multisell near"}, 0, 0}}}}},
		{"four commands deep", 76, nil},
		{"not a multisell product", 57, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []source
			for _, s := range m.multisellSources(tt.product) {
				got = append(got, source{s.list.name, s.list.id, s.list.applyTaxes, s.entry, reachedOf(s.list.reach)})
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("multisellSources(%d) = %+v, want %+v", tt.product, got, tt.want)
			}
		})
	}
	if src := m.multisellSources(2517); len(src) == 1 && !reflect.DeepEqual(src[0].list.rows, dp.Multisells[0].Rows) {
		t.Errorf("duals rows = %+v, want the list's", src[0].list.rows)
	}

	dp.HTML = nil
	if got := NewTravelMap(dp, DefaultSupplyConfig()).multisells; got != nil {
		t.Errorf("multisells without an html directory = %+v, want none", got)
	}
}

// TestShippedMultisellSources checks the multisell sources of the shipped
// datapack that BOT_DATAPACK_XML names, and skips without it: the shadow
// weapon merchants and the dual sword blacksmiths reach their lists, the
// Oren and Hunters Village merchants on the shadow lists and the unspawned
// Mammon blacksmith do not.
func TestShippedMultisellSources(t *testing.T) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	m, err := shippedTravel()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	find := func(product int32, list string) *multisellList {
		for _, s := range m.multisellSources(product) {
			if s.list.name == list {
				return s.list
			}
		}
		t.Fatalf("product %d: no source on list %s", product, list)
		return nil
	}
	shadowNPCs := []int32{30084, 30085, 30837, 30890, 30891, 31256, 31257, 31300, 31301, 31945, 31946}
	blacksmiths := []int32{30283, 30298, 30300, 30307, 30317, 30363, 30458, 30471, 30526, 30527, 30564, 30688, 30898, 31583, 31990}
	tests := []struct {
		name       string
		product    int32
		list       string
		id         int32
		applyTaxes bool
		npcs       []int32
		bypasses   []string
		min, max   int
	}{
		{"dual sword", 2516, "1001", 1507424, false, blacksmiths, []string{"Link common/duals_01.htm", "multisell 1001"}, 0, 0},
		{"shadow 40-45", 8837, "319463001", -1899248645, true, shadowNPCs, []string{"Multisell_Shadow", "multisell 319463001"}, 40, 45},
		{"luxury Flamberge", 71, "300974001", 1399408846, false, []int32{30097}, []string{"multisell 300974001"}, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := find(tt.product, tt.list)
			if l.id != tt.id || l.applyTaxes != tt.applyTaxes {
				t.Errorf("list %s: id %d, applyTaxes %v; want %d, %v", tt.list, l.id, l.applyTaxes, tt.id, tt.applyTaxes)
			}
			var npcs []int32
			for _, r := range l.reach {
				npcs = append(npcs, r.npc)
				if !slices.Equal(r.bypasses, tt.bypasses) || r.minLevel != tt.min || r.maxLevel != tt.max {
					t.Errorf("list %s npc %d: path %q levels %d-%d, want %q %d-%d", tt.list, r.npc, r.bypasses, r.minLevel, r.maxLevel, tt.bypasses, tt.min, tt.max)
				}
			}
			if !slices.Equal(npcs, tt.npcs) {
				t.Errorf("list %s reached from %v, want %v", tt.list, npcs, tt.npcs)
			}
		})
	}
	for _, srcs := range m.multisells {
		for _, s := range srcs {
			for _, r := range s.list.reach {
				if r.npc == 31126 {
					t.Errorf("list %s reached from the unspawned Mammon blacksmith 31126", s.list.name)
				}
			}
		}
	}
}

// loadHTML is the server's page cache over dir.
func loadHTML(t *testing.T, dir string) *sharedxml.HTML {
	t.Helper()
	html, _, err := sharedxml.LoadHTML(dir)
	if err != nil {
		t.Fatal(err)
	}
	return html
}
