package botregistry

import (
	"errors"
	"math"
	"testing"
)

// TestKillFalloffSettings (#1039): kill_falloff_gap is a number of 0 or more
// and kill_falloff_factor a float in (0, 1], both applying now; anything
// else is ErrSetting, and a merge copies the factor.
func TestKillFalloffSettings(t *testing.T) {
	gap := settingNamed(t, "kill_falloff_gap")
	if gap.Flag != "kill-falloff-gap" || gap.Applies != AppliesNow || gap.Min != 0 || gap.Max != math.MaxInt64 {
		t.Fatalf("kill_falloff_gap %+v, want 0 or more, applying now", gap)
	}
	factor := settingNamed(t, "kill_falloff_factor")
	if factor.Flag != "kill-falloff-factor" || factor.Applies != AppliesNow || factor.Min != 0 || factor.Max != 0 {
		t.Fatalf("kill_falloff_factor %+v, want no number bounds, applying now", factor)
	}

	tests := []struct {
		name string
		s    Settings
		ok   bool
	}{
		{"stock", Settings{KillFalloffGap: to[int64](5), KillFalloffFactor: to(5.0 / 6.0)}, true},
		{"no falloff", Settings{KillFalloffFactor: to(1.0)}, true},
		{"gap 0", Settings{KillFalloffGap: to[int64](0)}, true},
		{"gap -1", Settings{KillFalloffGap: to[int64](-1)}, false},
		{"factor 0", Settings{KillFalloffFactor: to(0.0)}, false},
		{"factor below 0", Settings{KillFalloffFactor: to(-0.5)}, false},
		{"factor over 1", Settings{KillFalloffFactor: to(1.5)}, false},
		{"factor NaN", Settings{KillFalloffFactor: to(math.NaN())}, false},
		{"factor +Inf", Settings{KillFalloffFactor: to(math.Inf(1))}, false},
	}
	for _, tt := range tests {
		err := tt.s.Validate()
		if tt.ok != (err == nil) || (err != nil && !errors.Is(err, ErrSetting)) {
			t.Errorf("%s: Validate = %v, want ok %v", tt.name, err, tt.ok)
		}
	}

	in := Settings{KillFalloffGap: to[int64](0), KillFalloffFactor: to(1.0)}
	s := Settings{KillFalloffFactor: to(0.5)}.Merge(in)
	*in.KillFalloffFactor = 0.25
	if got := factor.Value(s); got != 1.0 {
		t.Fatalf("merged factor %v, want 1, sharing no memory", got)
	}
	if got := gap.Value(s); got != int64(0) {
		t.Fatalf("merged gap %v, want 0", got)
	}
	if got := factor.Value(Settings{}); got != nil {
		t.Fatalf("unset factor %v, want nil", got)
	}
}
