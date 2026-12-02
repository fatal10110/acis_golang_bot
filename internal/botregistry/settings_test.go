package botregistry

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// lockedBuffer is a log buffer the supervisor goroutine writes while the
// test reads it.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// to returns a pointer to v, for a Settings field.
func to[T any](v T) *T { return &v }

// flagSettings is every setting at its flag's default.
func flagSettings() Settings {
	return Settings{
		Commanders: to([]int32{}), GMMinLevel: to[int64](0), MaxOnline: to[int64](10), ServitorLines: to(false),
		StoreBudget: to[int64](500000), ValuablesBudget: to[int64](2000000), WorkshopBudget: to[int64](3000000),
		StoresPerTown: to[int64](5), StoreSpacing: to[int64](150), AdsPerHour: to[int64](30), AdRegionGapMS: to[int64](60000),
		PartyBand: to[int64](3), PartyMaxSpread: to[int64](5),
	}
}

func TestRegistrySettingsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	r := openPanel(t, dir)
	if got := r.Settings(); !reflect.DeepEqual(got, Settings{}) {
		t.Fatalf("new registry settings %+v, want none saved", got)
	}
	saved := Settings{Commanders: to([]int32{9, 3, 9}), MaxOnline: to[int64](4), ServitorLines: to(true), AdRegionGapMS: to[int64](5000), StoreSpacing: to[int64](0)}
	if err := r.SetSettings(saved); err != nil {
		t.Fatal(err)
	}
	writes := r.writes
	if err := r.SetSettings(saved); err != nil {
		t.Fatal(err)
	}
	if r.writes != writes {
		t.Fatal("unchanged settings saved again")
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Version  int             `json:"version"`
		Settings json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	if f.Version != 2 {
		t.Fatalf("file version %d, want 2", f.Version)
	}
	if want := `"store_spacing": 0`; !strings.Contains(string(f.Settings), want) || strings.Contains(string(f.Settings), "store_budget") {
		t.Fatalf("file settings %s: want a saved 0 kept and unsaved fields left out", f.Settings)
	}
	r = openPanel(t, dir)
	want := Settings{Commanders: to([]int32{3, 9}), MaxOnline: to[int64](4), ServitorLines: to(true), AdRegionGapMS: to[int64](5000), StoreSpacing: to[int64](0)}
	if got := r.Settings(); !reflect.DeepEqual(got, want) {
		t.Fatalf("reopened settings %+v, want %+v", got, want)
	}
}

func TestSettingsBounds(t *testing.T) {
	tests := []struct {
		name string
		s    Settings
		ok   bool
	}{
		{"none", Settings{}, true},
		{"every flag default", flagSettings(), true},
		{"gm level 8", Settings{GMMinLevel: to[int64](8)}, true},
		{"gm level 9", Settings{GMMinLevel: to[int64](9)}, false},
		{"gm level -1", Settings{GMMinLevel: to[int64](-1)}, false},
		{"max online 0", Settings{MaxOnline: to[int64](0)}, false},
		{"store budget 0", Settings{StoreBudget: to[int64](0)}, false},
		{"valuables budget 0", Settings{ValuablesBudget: to[int64](0)}, false},
		{"workshop budget 0", Settings{WorkshopBudget: to[int64](0)}, false},
		{"stores per town 0", Settings{StoresPerTown: to[int64](0)}, false},
		{"store spacing -1", Settings{StoreSpacing: to[int64](-1)}, false},
		{"store spacing past int32", Settings{StoreSpacing: to[int64](1 << 31)}, false},
		{"ads per hour 0", Settings{AdsPerHour: to[int64](0)}, false},
		{"ad gap 999 ms", Settings{AdRegionGapMS: to[int64](999)}, false},
		{"ad gap 1 s", Settings{AdRegionGapMS: to[int64](1000)}, true},
		{"commander 0", Settings{Commanders: to([]int32{5, 0})}, false},
		{"commander negative", Settings{Commanders: to([]int32{-5})}, false},
		{"no commanders", Settings{Commanders: to([]int32{})}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.s.Validate()
			if (err == nil) != tt.ok || (err != nil && !errors.Is(err, ErrSetting)) {
				t.Fatalf("Validate = %v, want ok %v", err, tt.ok)
			}
			r := openPanel(t, t.TempDir())
			if err := r.SetSettings(tt.s); (err == nil) != tt.ok {
				t.Fatalf("SetSettings = %v, want ok %v", err, tt.ok)
			}
			if !tt.ok && !reflect.DeepEqual(r.Settings(), Settings{}) {
				t.Fatalf("refused settings kept: %+v", r.Settings())
			}
		})
	}
}

func TestRegistryRefusesBadSettingsFile(t *testing.T) {
	dir := t.TempDir()
	content := `{"version": 2, "settings": {"max_online": 0}, "prefixes": [], "bots": []}`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := Open(dir)
	if err == nil {
		_ = r.Close()
		t.Fatal("Open accepted max_online 0")
	}
	if !errors.Is(err, ErrSetting) || !strings.Contains(err.Error(), "max_online") {
		t.Fatalf("Open err = %v, want the setting named", err)
	}
}

// TestRegistryStartSettings: an old file without settings starts on the
// flags; a saved value wins over its flag, given or default, and a Warn
// names a given flag it overrides.
func TestRegistryStartSettings(t *testing.T) {
	dir := t.TempDir()
	content := `{"version": 1, "login_spacing_ms": 3000, "prefixes": [], "bots": []}`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	r := openPanel(t, dir)
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	flags := flagSettings()
	explicit := func(flag string) bool { return flag == "max-online" || flag == "stores-per-town" }
	if got := r.StartSettings(flags, explicit, log); !reflect.DeepEqual(got, flags) {
		t.Fatalf("old file starts on %+v, want the flags %+v", got, flags)
	}
	if logs.Len() != 0 {
		t.Fatalf("logs %q, want none with nothing saved", logs.String())
	}

	// Saved: max online (given on the command line, differs), the store
	// budget (flag default), stores per town (given, the same value).
	if err := r.SetSettings(Settings{MaxOnline: to[int64](3), StoreBudget: to[int64](7), StoresPerTown: to[int64](5)}); err != nil {
		t.Fatal(err)
	}
	got := r.StartSettings(flags, explicit, log)
	want := flagSettings()
	want.MaxOnline, want.StoreBudget = to[int64](3), to[int64](7)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("start settings %+v, want %+v", got, want)
	}
	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "level=WARN") || !strings.Contains(lines[0], "flag=max-online") ||
		!strings.Contains(lines[0], "flag_value=10") || !strings.Contains(lines[0], "used=3") {
		t.Fatalf("logs %q, want one Warn naming max-online, its flag value and the value used", logs.String())
	}
}

// TestSupervisorSetSettings: a change applies through ApplySettings, is
// logged, kept, and reported with its source; a refused one changes
// nothing; lowering the online cap refuses spawns and keeps the bots online.
func TestSupervisorSetSettings(t *testing.T) {
	dir := t.TempDir()
	reg := openPanel(t, dir)
	var logs lockedBuffer
	var applied []Settings
	h := startSupervisor(t, reg, newClock(), 3, func(c *Config) {
		c.Flags = flagSettings()
		c.Flags.MaxOnline = to[int64](3)
		c.ApplySettings = func(s Settings) error {
			applied = append(applied, s)
			return nil
		}
		c.Log = slog.New(slog.NewTextHandler(&logs, nil))
	})
	ctx := t.Context()
	b1, r1 := h.create(t, "town", nil)
	b2, r2 := h.create(t, "support", nil)

	if err := h.sup.SetSettings(ctx, Settings{MaxOnline: to[int64](0)}); !errors.Is(err, ErrSetting) {
		t.Fatalf("max online 0 = %v, want ErrSetting", err)
	}
	if len(applied) != 0 || h.sup.MaxOnline() != 3 {
		t.Fatalf("a refused change applied: %d applies, cap %d", len(applied), h.sup.MaxOnline())
	}

	if err := h.sup.SetSettings(ctx, Settings{MaxOnline: to[int64](1), Commanders: to([]int32{42})}); err != nil {
		t.Fatal(err)
	}
	if h.sup.MaxOnline() != 1 {
		t.Fatalf("cap %d, want 1", h.sup.MaxOnline())
	}
	if len(applied) != 1 || *applied[0].MaxOnline != 1 || !reflect.DeepEqual(*applied[0].Commanders, []int32{42}) || *applied[0].StoreBudget != 500000 {
		t.Fatalf("applied %+v, want every setting with the change", applied)
	}
	// Both bots stay online; a new one is refused.
	l := h.list(t)
	if len(l) != 2 || l[b1.Account].Run != RunActive || l[b2.Account].Run != RunActive {
		t.Fatalf("after lowering the cap: %+v, want both running", l)
	}
	if _, err := h.sup.Create(ctx, "town", nil); !errors.Is(err, ErrMaxOnline) {
		t.Fatalf("Create past the lowered cap: %v", err)
	}
	for _, want := range []string{`msg="setting changed" setting=max_online old=3 new=1`, `setting=commanders old=[] new=[42]`} {
		if !strings.Contains(logs.String(), want) {
			t.Fatalf("logs %q, want %q", logs.String(), want)
		}
	}

	effective, saved, err := h.sup.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if *effective.MaxOnline != 1 || *effective.AdsPerHour != 30 || saved.AdsPerHour != nil || *saved.MaxOnline != 1 {
		t.Fatalf("effective %+v saved %+v, want the saved cap and the flag's ads", effective, saved)
	}
	h.stop(t, r1, r2)
	if got := reg.Settings(); !reflect.DeepEqual(got, Settings{MaxOnline: to[int64](1), Commanders: to([]int32{42})}) {
		t.Fatalf("kept %+v", got)
	}
}
