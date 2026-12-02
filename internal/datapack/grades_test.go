package datapack

import (
	"reflect"
	"strings"
	"testing"
)

// TestLoadItemGrades checks the grade table (#1003): every template with a
// crystal_type of D or up, whatever its type, a graded etc item the Etc
// table leaves out (an Elixir) included, a no-grade one left out, and a
// redeclared id keeping its last grade.
func TestLoadItemGrades(t *testing.T) {
	dir := writeXMLFile(t, "a.xml", `<list>
	<item id="1" type="Weapon" name="Falchion"><set name="crystal_type" val="D"/></item>
	<item id="1835" type="EtcItem" name="Soulshot: No Grade"><set name="etcitem_type" val="SHOT"/></item>
	<item id="1463" type="EtcItem" name="Soulshot: D-grade">
		<set name="etcitem_type" val="SHOT"/><set name="crystal_type" val="D"/>
	</item>
	<item id="8623" type="EtcItem" name="Elixir of Life (D-Grade)">
		<set name="etcitem_type" val="ELIXIR"/><set name="crystal_type" val="D"/>
	</item>
	<item id="8639" type="EtcItem" name="Elixir of CP (S-Grade)">
		<set name="etcitem_type" val="ELIXIR"/><set name="crystal_type" val="S"/>
	</item>
	<item id="4" type="EtcItem" name="Old"><set name="crystal_type" val="C"/></item>
	<item id="4" type="EtcItem" name="New"/>
</list>`)
	got, err := LoadItems(dir)
	if err != nil {
		t.Fatalf("LoadItems: %v", err)
	}
	if _, ok := got.Etc[8623]; ok {
		t.Fatal("fixture: the Elixir is an Etc template; the test needs one Etc leaves out")
	}
	want := map[int32]int{1: 1, 1463: 1, 8623: 1, 8639: 5}
	if !reflect.DeepEqual(got.Grades, want) {
		t.Errorf("Grades = %v, want %v", got.Grades, want)
	}
	bad := writeXMLFile(t, "a.xml", `<list><item id="9" type="EtcItem" name="X"><set name="crystal_type" val="Q"/></item></list>`)
	if _, err := LoadItems(bad); err == nil || !strings.Contains(err.Error(), "crystal_type") {
		t.Errorf("LoadItems err = %v, want one naming crystal_type", err)
	}
}
