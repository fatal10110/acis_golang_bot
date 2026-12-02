package botparty

import (
	"reflect"
	"testing"
)

// TestPlanSpreadSettings checks grouping on a Band and MaxSpread changed from the defaults
// (#1006): MaxSpread 25 lets a group carry a stranded candidate 21 levels below its leader, the
// defaults and MaxSpread 20 do not; Band 4 lets a healer 4 levels under the farmer join. The
// cutoff is none: the server's default level 20 keeps a member 21 below out (TestPlanXPCutoff).
func TestPlanSpreadSettings(t *testing.T) {
	policy := func(band, spread int32) Policy {
		p := DefaultPolicy()
		p.Band, p.MaxSpread, p.XPCutoff = band, spread, XPCutoff{Method: CutoffNone}
		return p
	}
	carried := []Candidate{farmer("F", 26, 0), healer("H", 25, 100), stranded(support("Str", 5, 900))}
	tests := []struct {
		name string
		cs   []Candidate
		p    Policy
		want map[string][]string
	}{
		{"stranded 21 below, max spread 25", carried, policy(3, 25), map[string][]string{"F": {"H", "Str"}}},
		{"stranded 21 below, max spread 20", carried, policy(3, 20), map[string][]string{"F": {"H"}}},
		{"stranded 21 below, defaults", carried, DefaultPolicy(), map[string][]string{"F": {"H"}}},
		{"healer 4 under, band 4", []Candidate{farmer("F", 20, 0), healer("H", 16, 100)}, policy(4, 5), map[string][]string{"F": {"H"}}},
		{"healer 4 under, band 3", []Candidate{farmer("F", 20, 0), healer("H", 16, 100)}, policy(3, 5), map[string][]string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, _ := formed(tt.cs, tt.p); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("parties %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCheckSpread(t *testing.T) {
	tests := []struct {
		band, spread int64
		ok           bool
	}{
		{3, 5, true},
		{0, 0, true},
		{5, 5, true},
		{3, 25, true},
		{SpreadLimit, SpreadLimit, true},
		{-1, 5, false},
		{6, 5, false},
		{3, SpreadLimit + 1, false},
		{0, -1, false},
	}
	for _, tt := range tests {
		if err := CheckSpread(tt.band, tt.spread); (err == nil) != tt.ok {
			t.Errorf("CheckSpread(%d, %d) = %v, want ok %v", tt.band, tt.spread, err, tt.ok)
		}
	}
}
