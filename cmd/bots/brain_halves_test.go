package main

import "testing"

// TestBrainHalves checks the hook the organizers read: nil unless the share is strictly between
// 0 and 1, and then the half is the draw the bot's own config uses (TestBrainShareGroups pins
// hz1 to hz6 at a share of 0.5), whatever the preset.
func TestBrainHalves(t *testing.T) {
	accounts := []string{"hz1", "hz2", "hz3", "hz4", "hz5", "hz6"}
	for _, tt := range []struct {
		name string
		c    brainChoice
		want []bool // nil: no hook
	}{
		{"default", brainChoice{}, nil},
		{"share 0", brainChoice{share: 0}, nil},
		{"share 1", brainChoice{share: 1}, nil},
		{"-brain new", brainChoice{flag: brainNew}, nil},
		{"-brain present", brainChoice{flag: brainPresent}, nil},
		{"half", brainChoice{share: 0.5}, []bool{false, false, true, false, true, false}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			hook := tt.c.halves()
			if (hook == nil) != (tt.want == nil) {
				t.Fatalf("hook nil %v, want %v", hook == nil, tt.want == nil)
			}
			for _, preset := range []string{"hunter", "support"} {
				for i, a := range accounts {
					if tt.want == nil {
						break
					}
					if got := hook(preset, a); got != tt.want[i] {
						t.Errorf("%s %s: new brain %v, want %v", preset, a, got, tt.want[i])
					}
				}
			}
			if tt.want != nil && hook("nosuchpreset", "hz3") {
				t.Error("a preset the build does not know is on the new brain")
			}
		})
	}
}
