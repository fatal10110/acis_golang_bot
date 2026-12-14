package datapack

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"
)

func TestLoadTeleportsSample(t *testing.T) {
	got, err := LoadTeleports(filepath.Join("testdata", "xml", "teleports.xml"))
	if err != nil {
		t.Fatal(err)
	}
	teleport := func(desc string, kind travel.Kind, priceID, price, x, y, z int) travel.Teleport {
		return travel.Teleport{Location: location.Location{X: x, Y: y, Z: z}, Description: desc, Kind: kind, PriceID: priceID, PriceCount: price}
	}
	want := travel.TeleportTable{
		30006: {
			teleport("The Village of Gludin", travel.KindStandard, 57, 18000, -80749, 149834, -3043),
			teleport("Clan Hall", travel.KindClanHallFunctionLevel1, 57, 500, -84000, 244000, -3700),
			// type defaults to STANDARD, as on the server.
			teleport("Elven Ruins", travel.KindStandard, 57, 830, -112367, 234703, -3688),
		},
		30598: {teleport("Dark Elf Village", travel.KindNewbieToken, 8542, 1, 9716, 15502, -4500)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadTeleports = %+v, want %+v", got, want)
	}
	dp, err := Load(filepath.Join("testdata", "xml"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(dp.Teleports, want) {
		t.Fatalf("Load Teleports = %+v, want %+v", dp.Teleports, want)
	}
}

// TestLoadTeleportsPastInt32 checks what the bot adds to the server's
// loaders: a number its int32 positions and prices cannot hold fails.
func TestLoadTeleportsPastInt32(t *testing.T) {
	write := func(body string) string {
		return filepath.Join(writeXMLFile(t, "a.xml", body), "a.xml")
	}
	body := `<list><telPosList npcId="1"><loc desc="d" priceId="57" priceCount="2147483648" x="1" y="2" z="3"/></telPosList></list>`
	if _, err := LoadTeleports(write(body)); err == nil || !strings.Contains(err.Error(), "past int32") {
		t.Errorf("LoadTeleports error = %v, want past int32", err)
	}
	body = `<list><telPosList npcId="1"><loc x="1" y="-2147483649" z="3"/></telPosList></list>`
	if _, err := LoadInstantTeleports(write(body)); err == nil {
		t.Error("LoadInstantTeleports read a coordinate past int32")
	}
}
