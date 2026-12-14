package datapack

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/travel"
)

func TestLoadInstantTeleports(t *testing.T) {
	want := travel.InstantTable{31114: {{X: -53174, Y: -250275, Z: -7911}}}
	got, err := LoadInstantTeleports(filepath.Join("testdata", "xml", "instantTeleports.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadInstantTeleports = %+v, want %+v", got, want)
	}
	dp, err := Load(filepath.Join("testdata", "xml"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(dp.InstantTeleports, want) {
		t.Fatalf("Load InstantTeleports = %+v, want %+v", dp.InstantTeleports, want)
	}
}

func TestSevenSignsEvent(t *testing.T) {
	for ev, want := range map[string]bool{
		"ssq_event": true, "ssq_seal1_twilight": true, "ssq_seal2_dawn": true, "ssq_seal1_none": true,
		"": false, "christmas": false, "valentine": false,
	} {
		if got := SevenSignsEvent(ev); got != want {
			t.Errorf("SevenSignsEvent(%q) = %v, want %v", ev, got, want)
		}
	}
}
