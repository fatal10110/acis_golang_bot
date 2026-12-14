package datapack

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestLoadWaterZones checks the boxes the planner's water is made of: the
// server's cuboids in file order, corners and Z band normalized, and every
// other shape refused rather than dropped.
func TestLoadWaterZones(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		want    []WaterZone
		wantErr string
	}{
		{
			name: "cuboids in file order, normalized",
			body: `<list>
				<zone name="a" shape="Cuboid" minZ="-4784" maxZ="-3784"><node x="-163840" y="163839"/><node x="-131072" y="196607"/></zone>
				<zone shape="Cuboid" minZ="337" maxZ="237"><node x="-117492" y="46588"/><node x="-118668" y="45364"/></zone>
			</list>`,
			want: []WaterZone{
				{X1: -163840, Y1: 163839, X2: -131072, Y2: 196607, MinZ: -4784, MaxZ: -3784},
				{X1: -118668, Y1: 45364, X2: -117492, Y2: 46588, MinZ: 237, MaxZ: 337},
			},
		},
		{name: "no zones", body: `<list/>`},
		{
			name:    "polygon",
			body:    `<list><zone shape="NPoly" minZ="0" maxZ="10"><node x="0" y="0"/><node x="5" y="0"/><node x="5" y="5"/></zone></list>`,
			wantErr: "no cuboid is not modeled",
		},
		{
			name:    "cylinder",
			body:    `<list><zone shape="Cylinder" minZ="0" maxZ="10" rad="500"><node x="0" y="0"/></zone></list>`,
			wantErr: "no vertex ring",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := LoadWaterZones(writeXMLFile(t, "WaterZone.xml", tt.body))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("LoadWaterZones error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("LoadWaterZones: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("LoadWaterZones = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestLoadReadsWaterZones checks that Load reads zones/WaterZone.xml, and
// that a directory without it fails rather than loading no water.
func TestLoadReadsWaterZones(t *testing.T) {
	dp, err := Load(filepath.Join("testdata", "xml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(dp.WaterZones) != 2 || dp.WaterZones[1].MinZ != 237 {
		t.Errorf("WaterZones = %+v, want the fixture's two zones", dp.WaterZones)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "PeaceZone.xml"), []byte("<list/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadWaterZones(dir); err == nil || !strings.Contains(err.Error(), "WaterZone.xml") {
		t.Errorf("LoadWaterZones err = %v, want one naming WaterZone.xml", err)
	}
}
