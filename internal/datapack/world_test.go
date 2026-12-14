package datapack

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestLoadWorldProblemsAndHTML checks what Load wires up for the world
// tables: the names their loaders do not read, and an html page the server
// cannot read, reach Datapack.Problems; the pages are served by the
// server's page cache.
func TestLoadWorldProblemsAndHTML(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "xml")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("testdata", "xml"))); err != nil {
		t.Fatal(err)
	}
	// An attribute no loader reads, on the first element of each tag.
	for file, tag := range map[string]string{
		"teleports.xml":         "<loc ",
		"instantTeleports.xml":  "<loc ",
		"restartPointAreas.xml": "<area ",
		"zones/TownZone.xml":    "<zone ",
		"zones/WaterZone.xml":   "<zone ",
	} {
		path := filepath.Join(dir, filepath.FromSlash(file))
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		changed := strings.Replace(string(data), tag, tag+`shiny="1" `, 1)
		if changed == string(data) {
			t.Fatalf("%s has no %q", file, tag)
		}
		if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	pages := filepath.Join(root, "html", "merchant")
	if err := os.MkdirAll(pages, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"1.htm": `<a action="bypass npc_%objectId%_Buy 1">`, "2.htm": "\xff\xfe"} {
		if err := os.WriteFile(filepath.Join(pages, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	dp, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range dp.Problems {
		rel, err := filepath.Rel(root, p.File)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, filepath.ToSlash(rel)+" "+p.Attr)
	}
	slices.Sort(got)
	want := []string{
		"html/merchant/2.htm ",
		"xml/instantTeleports.xml shiny",
		"xml/restartPointAreas.xml shiny",
		"xml/teleports.xml shiny",
		"xml/zones/TownZone.xml shiny",
		"xml/zones/WaterZone.xml shiny",
	}
	if !slices.Equal(got, want) {
		t.Errorf("Problems = %q, want %q", got, want)
	}
	if page, ok := dp.HTML.Get("merchant/1.htm"); !ok || !slices.Equal(PageBypasses(page), []string{"Buy 1"}) {
		t.Errorf("page 1 = %q, %v", page, ok)
	}
}
