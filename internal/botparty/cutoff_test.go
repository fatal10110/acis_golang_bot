package botparty

import (
	"reflect"
	"testing"
)

// TestXPCutoffCounts checks the cutoff against the server's PartyXPRules.Shares (player/
// party_reward.go) as a table: level N counts top-N and above, percentage P a squared level of
// at least P % of the sum, auto one at least 1-1/(1+bonus[n]-bonus[n-1]) of it (n=2: 0.2308,
// n=3: 0.0826), none and the zero cutoff every level, a method the server does not name none.
func TestXPCutoffCounts(t *testing.T) {
	tests := []struct {
		x      XPCutoff
		levels []int32
		want   bool
	}{
		{DefaultXPCutoff, []int32{30, 10}, true},
		{DefaultXPCutoff, []int32{30, 9}, false},
		{DefaultXPCutoff, []int32{30, 5}, false},
		{XPCutoff{Method: CutoffLevel, Level: 25}, []int32{30, 5}, true},
		// 5^2*100 = 2500 < (900+25)*3 = 2775; 6^2*100 = 3600 >= 936*3.
		{XPCutoff{Method: CutoffPercentage, Percent: 3}, []int32{30, 5}, false},
		{XPCutoff{Method: CutoffPercentage, Percent: 3}, []int32{30, 6}, true},
		// n=2: 16^2 = 256 < 1156*0.2308 = 266.8; 17^2 = 289 >= 1189*0.2308 = 274.4.
		{XPCutoff{Method: CutoffAuto}, []int32{30, 16}, false},
		{XPCutoff{Method: CutoffAuto}, []int32{30, 17}, true},
		// n=3: 10^2 = 100 >= 1900*0.0826 = 156.9 fails; 13^2 = 169 >= 1969*0.0826 = 162.6.
		{XPCutoff{Method: CutoffAuto}, []int32{30, 30, 10}, false},
		{XPCutoff{Method: CutoffAuto}, []int32{30, 30, 13}, true},
		{XPCutoff{Method: CutoffNone}, []int32{80, 1}, true},
		{XPCutoff{}, []int32{80, 1}, true},
		{XPCutoff{Method: "bogus"}, []int32{20, 20}, false},
		{DefaultXPCutoff, nil, true},
	}
	for _, tt := range tests {
		if got := tt.x.Counts(tt.levels); got != tt.want {
			t.Errorf("%v.Counts(%v) = %v, want %v", tt.x, tt.levels, got, tt.want)
		}
	}
}

func TestParseXPCutoff(t *testing.T) {
	tests := []struct {
		in   string
		want XPCutoff
		ok   bool
	}{
		{"level 20", DefaultXPCutoff, true},
		{" LEVEL  0 ", XPCutoff{Method: CutoffLevel}, true},
		{"none", XPCutoff{Method: CutoffNone}, true},
		{"auto", XPCutoff{Method: CutoffAuto}, true},
		{"percentage 3", XPCutoff{Method: CutoffPercentage, Percent: 3}, true},
		{"percentage 2.5", XPCutoff{Method: CutoffPercentage, Percent: 2.5}, true},
		{"", XPCutoff{}, false},
		{"level", XPCutoff{}, false},
		{"level -1", XPCutoff{}, false},
		{"level 81", XPCutoff{}, false},
		{"level 2.5", XPCutoff{}, false},
		{"percentage 101", XPCutoff{}, false},
		{"percentage NaN", XPCutoff{}, false},
		{"none 3", XPCutoff{}, false},
		{"bogus", XPCutoff{}, false},
	}
	for _, tt := range tests {
		got, err := ParseXPCutoff(tt.in)
		if (err == nil) != tt.ok || got != tt.want {
			t.Errorf("ParseXPCutoff(%q) = %v, %v; want %v, ok %v", tt.in, got, err, tt.want, tt.ok)
			continue
		}
		if tt.ok {
			if back, err := ParseXPCutoff(got.String()); err != nil || back != got {
				t.Errorf("ParseXPCutoff(%q) = %v, %v; want %v back", got.String(), back, err, got)
			}
		}
	}
	if got := (XPCutoff{}).String(); got != "none" {
		t.Errorf("zero cutoff %q, want none", got)
	}
}

// TestPlanXPCutoff checks forming (#1007): with MaxSpread 30, a group carries a stranded
// candidate 25 levels below its leader under the cutoff none and level 25, never under the
// server's default level 20.
func TestPlanXPCutoff(t *testing.T) {
	policy := func(x XPCutoff) Policy {
		p := DefaultPolicy()
		p.MaxSpread, p.XPCutoff = 30, x
		return p
	}
	carried := []Candidate{farmer("F", 30, 0), healer("H", 29, 100), stranded(support("Str", 5, 900))}
	tests := []struct {
		name string
		p    Policy
		want map[string][]string
	}{
		{"none", policy(XPCutoff{Method: CutoffNone}), map[string][]string{"F": {"H", "Str"}}},
		{"level 25", policy(XPCutoff{Method: CutoffLevel, Level: 25}), map[string][]string{"F": {"H", "Str"}}},
		{"level 20", policy(DefaultXPCutoff), map[string][]string{"F": {"H"}}},
		{"percentage 3", policy(XPCutoff{Method: CutoffPercentage, Percent: 3}), map[string][]string{"F": {"H"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, _ := formed(carried, tt.p); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("parties %v, want %v", got, tt.want)
			}
		})
	}
}

// TestPlanXPCutoffKeeps checks keeping (#1007): a party of spread 25, kept under the cutoff none
// and a MaxSpread of 30, breaks as WhyCutoff on the next pass under level 20.
func TestPlanXPCutoffKeeps(t *testing.T) {
	st, cs := established(farmer("farm", 30, 0), support("sup", 5, 100))
	p := DefaultPolicy()
	p.MaxSpread, p.XPCutoff = 30, XPCutoff{Method: CutoffNone}
	st = run(t, st, cs, p, []step{{}})
	p.XPCutoff = DefaultXPCutoff
	run(t, st, cs, p, []step{{want: []string{"farm:unparty", "sup:unparty"}, why: WhyCutoff}})
}
