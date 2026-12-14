package datapack

import (
	"path/filepath"
	"testing"
)

// TestLoadHealSps checks Load hands bots the server's healSps table of
// healSps.xml: the entry of the skill level, else the one of the highest
// magic level not above the skill's.
func TestLoadHealSps(t *testing.T) {
	dp, err := Load(filepath.Join("testdata", "xml"))
	if err != nil {
		t.Fatal(err)
	}
	if n := dp.HealSps.Count(); n != 7 {
		t.Fatalf("HealSps holds %d entries, want 7", n)
	}
	for _, tt := range []struct {
		name                    string
		level, magicLevel, mAtk int
		want                    float64
	}{
		{"the skill level's entry", 11, 80, 875, 286},
		{"by magic level", 10, 74, 850, 281},
		{"short of M. Atk", 10, 74, 750, 231},
	} {
		if got := dp.HealSps.Calculate(1401, tt.level, tt.magicLevel, tt.mAtk); got != tt.want {
			t.Errorf("%s = %v, want %v", tt.name, got, tt.want)
		}
	}
}
