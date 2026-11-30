package datapack

import (
	"reflect"
	"testing"
)

func TestLoadItemInfos(t *testing.T) {
	dir := writeXMLFile(t, "a.xml", `<list>
	<item id="57" type="EtcItem" name="Adena">
		<set name="price" val="1"/><set name="is_stackable" val="true"/>
	</item>
	<item id="1" type="Weapon" name="Short Sword"><set name="weight" val="1600"/></item>
	<item id="2" type="EtcItem" name="Odd Trinket"><set name="weight" val="35"/></item>
	<item id="3" type="EtcItem" name="Old Name"><set name="weight" val="5"/></item>
	<item id="3" type="EtcItem" name="New Name"><set name="weight" val="6"/></item>
</list>`)
	got, err := LoadItems(dir)
	if err != nil {
		t.Fatalf("LoadItems: %v", err)
	}
	want := map[int32]ItemInfo{
		57: {Name: "Adena"}, 1: {Name: "Short Sword", Weight: 1600},
		2: {Name: "Odd Trinket", Weight: 35}, 3: {Name: "New Name", Weight: 6},
	}
	if !reflect.DeepEqual(got.Infos, want) {
		t.Errorf("Infos = %v, want %v", got.Infos, want)
	}
}

func TestLoadItemInfosBadWeight(t *testing.T) {
	dir := writeXMLFile(t, "a.xml", `<list><item id="2" type="EtcItem" name="X"><set name="weight" val="heavy"/></item></list>`)
	if _, err := LoadItems(dir); err == nil {
		t.Error("LoadItems accepted a non-numeric weight")
	}
}
