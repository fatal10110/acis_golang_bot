package datapack

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
)

// TestUnknownNames checks which problems stop a start (#1142): an unknown
// element or attribute in a table bots use, and nothing else.
func TestUnknownNames(t *testing.T) {
	attr := func(file string) sharedxml.Problem {
		return sharedxml.Problem{Kind: sharedxml.UnknownAttribute, File: file, Line: 3, Element: "list/zone", Attr: "shiny"}
	}
	for _, tt := range []struct {
		name string
		p    sharedxml.Problem
		stop bool
	}{
		{"attribute", attr("xml/npcs/20000.xml"), true},
		{"element", sharedxml.Problem{Kind: sharedxml.UnknownElement, File: "xml/teleports.xml", Element: "list/shiny"}, true},
		{"used zone file", attr("xml/zones/TownZone.xml"), true},
		{"water zone file", attr("xml/zones/WaterZone.xml"), true},
		{"unused zone file", attr("xml/zones/BossZone.xml"), false},
		{"zone type name outside zones", attr("xml/BossZone.xml"), true},
		{"rejected row", sharedxml.Problem{Kind: sharedxml.RejectedRow, File: "xml/buyLists.xml", Err: errors.New("repeated")}, false},
		{"unresolved value", sharedxml.Problem{Kind: sharedxml.UnresolvedValue, File: "xml/npcs/20000.xml", Err: errors.New("no item")}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := UnknownNames([]sharedxml.Problem{tt.p})
			if (err != nil) != tt.stop {
				t.Fatalf("UnknownNames(%v) = %v, want stop %v", tt.p, err, tt.stop)
			}
			if err != nil && (!strings.Contains(err.Error(), tt.p.File) || !strings.Contains(err.Error(), "shiny")) {
				t.Errorf("error %q does not name the file and the name", err)
			}
		})
	}
}

// TestUnknownNamesOfManyRows checks the message of a name repeated through a
// table, and of more names than it spells out.
func TestUnknownNamesOfManyRows(t *testing.T) {
	var problems []sharedxml.Problem
	for line := range 100 {
		problems = append(problems, sharedxml.Problem{Kind: sharedxml.UnknownAttribute, File: "items/a.xml", Line: line, Element: "list/item", Attr: "shiny"})
	}
	if got := UnknownNames(problems).Error(); strings.Count(got, "shiny") != 1 {
		t.Errorf("error %q, want the repeated name once", got)
	}
	for i := range namedUnknown + 4 {
		problems = append(problems, sharedxml.Problem{Kind: sharedxml.UnknownAttribute, File: "items/a.xml", Element: "list/item", Attr: fmt.Sprintf("new%d", i)})
	}
	if got := UnknownNames(problems).Error(); !strings.HasSuffix(got, "; and 5 more") {
		t.Errorf("error %q, want the names past the first %d counted", got, namedUnknown)
	}
}

// TestLoadFailureNamesUnknown checks that a load a renamed attribute fails
// says which name the loader did not know, not only what it missed.
func TestLoadFailureNamesUnknown(t *testing.T) {
	dir := testdataCopy(t)
	body := `<list><npc id="1" nmae="x" type="Monster"` + requiredStats + `></npc></list>`
	path := filepath.Join(dir, "npcs", "z.xml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(dir)
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "nmae") {
		t.Fatalf("Load error = %v, want it to name %s and nmae", err, path)
	}
}

// TestLoadWaterZonesUnknownName checks that the water model, which `bots
// navbuild` reads on its own, stops on a name in the water file and not on
// one in another zone file.
func TestLoadWaterZonesUnknownName(t *testing.T) {
	const zones = `<list><zone %s shape="Cuboid" minZ="0" maxZ="1"><node x="0" y="0"/><node x="1" y="1"/></zone></list>`
	dir := writeXMLFile(t, "WaterZone.xml", fmt.Sprintf(zones, `name="lake"`))
	write := func(file, attr string) {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(fmt.Sprintf(zones, attr)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("TownZone.xml", `shiny="1"`)
	if _, err := LoadWaterZones(dir); err != nil {
		t.Fatalf("LoadWaterZones with a name in TownZone.xml: %v", err)
	}
	write("WaterZone.xml", `shiny="1"`)
	_, err := LoadWaterZones(dir)
	if err == nil || !strings.Contains(err.Error(), "WaterZone.xml") || !strings.Contains(err.Error(), "shiny") {
		t.Fatalf("LoadWaterZones error = %v, want it to name WaterZone.xml and shiny", err)
	}
}
