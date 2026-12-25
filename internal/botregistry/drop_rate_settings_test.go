package botregistry

import (
	"errors"
	"math"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

var dropRateNames = []string{"drop_rate_items", "drop_rate_spoil", "drop_rate_currency"}

// TestDropRateSettings (#1556): the three drop rates are panel settings named
// as their flags, applying now, from 0 to botclient.DropRateMax, each set one
// checked on its own: NaN, a negative and a huge value are refused with
// ErrSetting, and an unset field is no rate of 1.
func TestDropRateSettings(t *testing.T) {
	for _, name := range dropRateNames {
		st := settingNamed(t, name)
		if st.Flag != "drop-rate-"+name[len("drop_rate_"):] || st.Applies != AppliesNow {
			t.Errorf("%s: flag %q applies %q, want its flag and now", name, st.Flag, st.Applies)
		}
	}
	set := func(name string, v float64) Settings {
		var s Settings
		switch name {
		case "drop_rate_items":
			s.DropRateItems = &v
		case "drop_rate_spoil":
			s.DropRateSpoil = &v
		default:
			s.DropRateCurrency = &v
		}
		return s
	}
	for _, name := range dropRateNames {
		for _, tt := range []struct {
			v  float64
			ok bool
		}{
			{0, true},
			{1, true},
			{2.5, true},
			{100, true},
			{botclient.DropRateMax, true},
			{-0.5, false},
			{botclient.DropRateMax * 2, false},
			{math.NaN(), false},
			{math.Inf(1), false},
			{math.Inf(-1), false},
		} {
			err := set(name, tt.v).Validate()
			if (err == nil) != tt.ok || (err != nil && !errors.Is(err, ErrSetting)) {
				t.Errorf("%s %v: Validate = %v, want ok %v and ErrSetting otherwise", name, tt.v, err, tt.ok)
			}
		}
		if got := settingNamed(t, name).Value(Settings{}); got != nil {
			t.Errorf("%s unset has value %v, want nil", name, got)
		}
		if got := settingNamed(t, name).Value(set(name, 100)); got != 100.0 {
			t.Errorf("%s set to 100 has value %v", name, got)
		}
	}
}

// TestDropRateMerge: each rate is merged on its own, a saved 0 and a saved 1
// survive, and the merged value shares no memory with its inputs; a field
// the patch leaves unset leaves the flag's.
func TestDropRateMerge(t *testing.T) {
	flags := Settings{DropRateItems: new(100.0), DropRateSpoil: new(1.0), DropRateCurrency: new(1000.0)}
	merged := flags.Merge(Settings{DropRateSpoil: new(0.0)})
	if *merged.DropRateItems != 100 || *merged.DropRateSpoil != 0 || *merged.DropRateCurrency != 1000 {
		t.Fatalf("merged %v %v %v, want 100, 0 and 1000", *merged.DropRateItems, *merged.DropRateSpoil, *merged.DropRateCurrency)
	}
	*merged.DropRateItems = 7
	if *flags.DropRateItems != 100 {
		t.Error("the merge shares memory with the flags")
	}
	if got := (Settings{}).Merge(Settings{}); got.DropRateItems != nil || got.DropRateSpoil != nil || got.DropRateCurrency != nil {
		t.Errorf("nothing set merged to %+v", got)
	}
}
