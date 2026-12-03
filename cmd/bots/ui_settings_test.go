package main

import (
	"bytes"
	"io"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestUIFlagSettings: the ui flags seed the settings, and the settings the
// start runs with set the options back.
func TestUIFlagSettings(t *testing.T) {
	o, err := parseUIFlags([]string{"-secret-file", "s", "-max-online", "7", "-commanders", "9,3", "-ad-region-gap", "90s", "-servitor-lines"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"max-online", "commanders", "ad-region-gap", "servitor-lines", "secret-file"} {
		if !o.explicit[f] {
			t.Errorf("-%s not marked given", f)
		}
	}
	if o.explicit["store-budget"] {
		t.Error("-store-budget marked given at its default")
	}
	s := o.flagSettings()
	if *s.MaxOnline != 7 || !slices.Equal(*s.Commanders, []int32{9, 3}) || *s.AdRegionGapMS != 90000 || !*s.ServitorLines ||
		*s.StoresPerTown != 5 || *s.StoreSpacing != 150 || *s.AdsPerHour != int64(botclient.DefaultAdProcessPerHour) || *s.GMMinLevel != 0 {
		t.Fatalf("flag settings %+v", s)
	}
	if err := s.Validate(); err != nil {
		t.Fatalf("the flags' defaults out of the settings' bounds: %v", err)
	}
	for _, st := range botregistry.SettingList() {
		if st.Value(s) == nil {
			t.Errorf("setting %s not seeded by its flag", st.Name)
		}
	}
	want := o
	o.useSettings(s)
	if !reflect.DeepEqual(o, want) {
		t.Fatalf("useSettings(flagSettings) = %+v, want the options unchanged %+v", o, want)
	}
	s.MaxOnline, s.StoreBudget = new(int64), new(int64)
	*s.MaxOnline, *s.StoreBudget = 2, 11
	o.useSettings(s)
	if o.maxOnline != 2 || o.store.budget != 11 {
		t.Fatalf("useSettings: max online %d store budget %d, want 2 and 11", o.maxOnline, o.store.budget)
	}
}

// TestUISavedSettingWinsOverFlag: a start takes the panel's saved value
// over a given flag's, with a Warn.
func TestUISavedSettingWinsOverFlag(t *testing.T) {
	reg, err := botregistry.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	saved := int64(4)
	if err := reg.SetSettings(botregistry.Settings{MaxOnline: &saved}); err != nil {
		t.Fatal(err)
	}
	o, err := parseUIFlags([]string{"-secret-file", "s", "-max-online", "7"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	o.useSettings(reg.StartSettings(o.flagSettings(), func(f string) bool { return o.explicit[f] }, slog.New(slog.NewTextHandler(&logs, nil))))
	if o.maxOnline != 4 {
		t.Fatalf("max online %d, want the saved 4", o.maxOnline)
	}
	if !strings.Contains(logs.String(), "level=WARN") || !strings.Contains(logs.String(), "flag=max-online") {
		t.Fatalf("logs %q, want a Warn naming -max-online", logs.String())
	}
}

// TestUISettingsApplyWhileRunning: a change reaches the authority, the store registry and
// the ad board at once, and each bot's next session.
func TestUISettingsApplyWhileRunning(t *testing.T) {
	o, err := parseUIFlags([]string{"-secret-file", "s", "-commanders", "5"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	auth := botclient.NewAuthority(botclient.AuthorityConfig{Commanders: o.gm.commanders, Clock: botclient.SystemClock{}})
	live := &liveSettings{auth: auth, stores: botclient.NewStoreRegistry(nil, nil, 5, 150), ads: botclient.NewAdBoard(time.Minute, 30)}
	s := o.flagSettings()
	if err := live.apply(s); err != nil {
		t.Fatal(err)
	}
	u := uiRunner{shared: shared{claims: botclient.NewPartyClaims(), stores: live.stores, ads: live.ads, travel: &botclient.TravelMap{}}, live: live}
	merchant, _ := findPreset("merchant")
	workshop, _ := findPreset(presetWorkshop)
	if got := u.brain(merchant, botregistry.Run{}).Persona.Store.Budget; got != o.store.budget {
		t.Fatalf("merchant store budget %d, want the flag's %d", got, o.store.budget)
	}

	ids, budget, valuables, wsBudget, perTown, spacing, ads, gap, lines := []int32{8}, int64(77), int64(88), int64(99), int64(2), int64(0), int64(3), int64(5000), true
	s.Commanders, s.StoreBudget, s.ValuablesBudget, s.WorkshopBudget = &ids, &budget, &valuables, &wsBudget
	s.StoresPerTown, s.StoreSpacing, s.AdsPerHour, s.AdRegionGapMS, s.ServitorLines = &perTown, &spacing, &ads, &gap, &lines
	if err := live.apply(s); err != nil {
		t.Fatal(err)
	}
	if got := auth.Commanders(); !slices.Equal(got, []int32{8}) {
		t.Fatalf("commanders %v, want [8]", got)
	}
	if n, sp := live.stores.Limits(); n != 2 || sp != 0 {
		t.Fatalf("store limits %d, %d, want 2, 0", n, sp)
	}
	if g, n := live.ads.Limits(); g != 5*time.Second || n != 3 {
		t.Fatalf("ad limits %s, %d, want 5s, 3", g, n)
	}
	m := u.brain(merchant, botregistry.Run{})
	if m.Persona.Store.Budget != 77 || !m.Persona.ServitorLines {
		t.Fatalf("next session: store budget %d servitor lines %v, want 77, true", m.Persona.Store.Budget, m.Persona.ServitorLines)
	}
	if m.Persona.Valuables.Enabled && m.Persona.Valuables.Budget != 88 {
		t.Fatalf("next session: valuables budget %d, want 88", m.Persona.Valuables.Budget)
	}
	if got := u.brain(workshop, botregistry.Run{}).Persona.Workshop.Budget; got != 99 {
		t.Fatalf("next session: workshop budget %d, want 99", got)
	}

	// Under the ad floor: refused before anything changes.
	low := int64(999)
	s.AdRegionGapMS, s.Commanders = &low, &[]int32{1}
	if err := live.apply(s); err == nil {
		t.Fatal("ad region gap under 1s applied")
	}
	if got := auth.Commanders(); !slices.Equal(got, []int32{8}) {
		t.Fatalf("commanders %v after a refusal, want [8]", got)
	}
}
