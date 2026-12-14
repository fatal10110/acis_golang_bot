package datapack

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadHennasSample(t *testing.T) {
	want := map[int32]Henna{
		1:  {SymbolID: 1, DyeID: 4445, DrawPrice: 37000, STR: 1, CON: -3, Classes: []int{1, 4, 7, 11, 15, 19, 22, 26, 29, 32, 35, 39, 42, 45, 47, 50, 54, 56}},
		8:  {SymbolID: 8, DyeID: 4452, DrawPrice: 37000, INT: 1, WIT: -3, Classes: []int{1, 4, 7, 11, 19, 22, 26, 32, 35, 39, 45, 47, 54, 56}},
		10: {SymbolID: 10, DyeID: 4454, DrawPrice: 37000, MEN: 1, WIT: -3, Classes: []int{11, 15, 26, 29, 39, 42, 50}},
		// No price: a free draw, as on the server; a stat of 0 changes nothing.
		46: {SymbolID: 46, DyeID: 4490, Classes: []int{16, 30}},
	}
	got, err := LoadHennas(filepath.Join("testdata", "xml", "hennas.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadHennas = %+v, want %+v", got, want)
	}
	dp, err := Load(filepath.Join("testdata", "xml"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(dp.Hennas, want) {
		t.Fatalf("Load Hennas = %+v, want %+v", dp.Hennas, want)
	}
}
