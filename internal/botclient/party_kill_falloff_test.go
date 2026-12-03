package botclient

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestKillFalloffSetting (#1039): the stock falloff is the server's 5 and
// 5/6 to the last bit and pays what the constants did at level gaps 0, 5, 6
// and 20; factor 1 pays the whole exp at any gap; another gap and factor
// price as the server's KillLevelFalloff does.
func TestKillFalloffSetting(t *testing.T) {
	def := DefaultKillFalloff()
	if def.Gap != 5 || def.Factor != 0.8333333333333334 {
		t.Fatalf("DefaultKillFalloff %+v, want gap 5, factor 0.8333333333333334", def)
	}
	tests := []struct {
		name     string
		f        KillFalloff
		top, mob int
		want     float64
	}{
		{"stock, gap 0", def, 30, 30, 1},
		{"stock, gap 5", def, 30, 25, 1},
		{"stock, gap 6", def, 30, 24, 5.0 / 6},
		{"stock, gap 20", def, 30, 10, math.Pow(5.0/6, 15)},
		{"stock, monster above", def, 5, 30, 1},
		{"factor 1, gap 0", KillFalloff{Gap: 5, Factor: 1}, 30, 30, 1},
		{"factor 1, gap 6", KillFalloff{Gap: 5, Factor: 1}, 30, 24, 1},
		{"factor 1, gap 20", KillFalloff{Gap: 5, Factor: 1}, 30, 10, 1},
		{"factor 1, gap 79", KillFalloff{Gap: 0, Factor: 1}, 80, 1, 1},
		{"gap 0 falls from the first level", KillFalloff{Gap: 0, Factor: 0.5}, 30, 28, 0.25},
		{"gap 10, at the gap", KillFalloff{Gap: 10, Factor: 0.5}, 30, 20, 1},
		{"gap 10, two past it", KillFalloff{Gap: 10, Factor: 0.5}, 30, 18, 0.25},
	}
	for _, tt := range tests {
		if got := tt.f.share(tt.top, tt.mob); math.Abs(got-tt.want) > 1e-12 {
			t.Errorf("%s: share(%d, %d) = %v, want %v", tt.name, tt.top, tt.mob, got, tt.want)
		}
	}
}

// TestKillFalloffCheck (#1039): a gap below 0 and a factor outside (0, 1],
// NaN included, are refused as the server's loader refuses them.
func TestKillFalloffCheck(t *testing.T) {
	tests := []struct {
		f       KillFalloff
		wantErr string
	}{
		{DefaultKillFalloff(), ""},
		{KillFalloff{Gap: 0, Factor: 1}, ""},
		{KillFalloff{Gap: 80, Factor: 0.01}, ""},
		{KillFalloff{Gap: -1, Factor: 1}, "kill falloff gap -1"},
		{KillFalloff{Gap: 5, Factor: 0}, "kill falloff factor 0"},
		{KillFalloff{Gap: 5, Factor: -0.5}, "kill falloff factor -0.5"},
		{KillFalloff{Gap: 5, Factor: 1.0000001}, "kill falloff factor 1.0000001"},
		{KillFalloff{Gap: 5, Factor: math.NaN()}, "kill falloff factor NaN"},
		{KillFalloff{Gap: 5, Factor: math.Inf(1)}, "kill falloff factor +Inf"},
	}
	for _, tt := range tests {
		err := tt.f.Check()
		if tt.wantErr == "" {
			if err != nil {
				t.Errorf("%+v: %v", tt.f, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
			t.Errorf("%+v: err %v, want %q", tt.f, err, tt.wantErr)
		}
	}
}

// TestPartyWideBandSpotNoFalloff (#1039): the band of TestPartyWideBandSpot
// under a server whose falloff is off (factor 1) ranks its spots by plain
// exp an hour: its leader takes the nearer level 2 toads at 200 exp a kill
// over the level 7 ones at 100, where the stock falloff picks the level 7
// ones. A change of the registry's falloff reaches the leader at its next
// pick.
func TestPartyWideBandSpotNoFalloff(t *testing.T) {
	spots := []datapack.Spot{expSpot("lv2", 1000, 2, 200), expSpot("lv7", 3000, 7, 100)}
	b := newLeadSpotBrain(t, 30, []PartyMember{mate(abelID, 5)}, spots...)
	setSquire(b, squire6, 5)
	b.world.Self.Level = 30
	if !b.leadsWide() {
		t.Fatal("a band of 5 to 30 not wide")
	}
	cands := []spotCand{{i: 0, d: 1000}, {i: 1, d: 3000}}
	if rates := b.partyExpRates(cands, at(0)); rates[1] <= rates[0] {
		t.Fatalf("stock falloff: exp an hour %v, want the level 7 toads over the level 2 ones", rates)
	}

	b.cfg.Spots.SetKillFalloff(KillFalloff{Gap: 5, Factor: 1})
	rates := b.partyExpRates(cands, at(0))
	if rates[1] <= 0 || rates[0] <= rates[1] {
		t.Fatalf("no falloff: exp an hour %v, want the level 2 toads over the level 7 ones", rates)
	}
	b.ruleSpot(at(time.Second))
	if !b.spot.held || spots[b.spot.idx].Maker != "lv2" {
		t.Fatalf("spot %+v: want lv2 claimed", b.spot)
	}
}
