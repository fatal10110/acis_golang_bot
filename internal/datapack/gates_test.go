package datapack

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLoadResidenceGates(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(`<?xml version="1.0" encoding="utf-8"?>`+"\n<list>"+body+"</list>"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("clanHalls.xml", `<clanHall id="63" alias="farm"><agit desc="Contestable Clan Hall"/><gates val="Farm_001;Farm_002;"/></clanHall><clanHall id="34"><agit/></clanHall>`)
	if gates, err := LoadResidenceGates(dir); err != nil || len(gates) != 1 {
		t.Fatalf("with no castles.xml: gates %v, %v, want the hall's alone", gates, err)
	}
	write("castles.xml", `<castle id="1"><gates val="outer_001; inner_001"/></castle>`)
	gates, err := LoadResidenceGates(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int][]string{63: {"Farm_001", "Farm_002"}, 1: {"outer_001", "inner_001"}}
	if len(gates) != len(want) {
		t.Fatalf("gates = %v, want %v", gates, want)
	}
	for id, names := range want {
		if !slices.Equal(gates[id], names) {
			t.Errorf("residence %d gates = %v, want %v", id, gates[id], names)
		}
	}
	write("castles.xml", `<castle id="1">`)
	if _, err := LoadResidenceGates(dir); err == nil {
		t.Fatal("a broken castles.xml loads")
	}
}
