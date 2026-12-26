package botpanel

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

func to[T any](v T) *T { return &v }

// rigFlags are the rig's flag values of every setting.
func rigFlags() botregistry.Settings {
	return botregistry.Settings{
		Commanders: to([]int32{}), GMMinLevel: to[int64](0), MaxOnline: to[int64](3), ServitorLines: to(false),
		StoreBudget: to[int64](500000), ValuablesBudget: to[int64](2000000), WorkshopBudget: to[int64](3000000),
		StoresPerTown: to[int64](5), StoreSpacing: to[int64](150), AdsPerHour: to[int64](30), AdRegionGapMS: to[int64](60000),
		PartyBand: to[int64](3), PartyMaxSpread: to[int64](5), PartyXPCutoff: to("level 20"),
		PartyWeights:   to("farmer=1 merchant=1 pvp=1 support=1 workshop=1"),
		KillFalloffGap: to[int64](5), KillFalloffFactor: to(5.0 / 6.0),
		DemandWeight: to(1.0), DemandHold: to[int64](60), DemandCooldown: to[int64](60), DemandKeep: to[int64](120),
		DropRateItems: to(1.0), DropRateSpoil: to(1.0), DropRateCurrency: to(1.0),
	}
}

// settingsOf decodes a settings answer by name.
func settingsOf(t *testing.T, body string) map[string]settingView {
	t.Helper()
	var v struct {
		Settings []settingView `json:"settings"`
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatal(err)
	}
	m := make(map[string]settingView, len(v.Settings))
	for _, s := range v.Settings {
		m[s.Name] = s
	}
	if len(m) != len(botregistry.SettingList()) {
		t.Fatalf("%d settings, want %d", len(m), len(botregistry.SettingList()))
	}
	return m
}

func TestPanelSettings(t *testing.T) {
	g := newRig(t, Config{})
	got := settingsOf(t, g.want(http.StatusOK, "GET", "/api/settings", nil))
	for name, s := range got {
		if s.Source != sourceFlag {
			t.Fatalf("%s source %q before any save, want flag", name, s.Source)
		}
	}
	if s := got["max_online"]; s.Value != float64(3) || s.Flag != "max-online" || s.Applies != botregistry.AppliesNewSpawns || *s.Min != 1 {
		t.Fatalf("max_online %+v, want the flag's 3, applying to new spawns, min 1", s)
	}
	if s := got["ad_region_gap_ms"]; s.Value != float64(60000) || *s.Min != 1000 || s.Applies != botregistry.AppliesNow {
		t.Fatalf("ad_region_gap_ms %+v", s)
	}
	if s := got["servitor_lines"]; s.Value != false || s.Min != nil || s.Applies != botregistry.AppliesNextSession {
		t.Fatalf("servitor_lines %+v", s)
	}
	if s := got["stores_per_town"]; s.Applies != botregistry.AppliesNewStores {
		t.Fatalf("stores_per_town %+v", s)
	}

	refused := []struct {
		name string
		body any
	}{
		{"empty", map[string]any{}},
		{"unknown setting", map[string]any{"timeout": 5}},
		{"secret is never a setting", map[string]any{"secret_file": "/x"}},
		{"max online 0", map[string]any{"max_online": 0}},
		{"gm level 9", map[string]any{"gm_min_level": 9}},
		{"store budget 0", map[string]any{"store_budget": 0}},
		{"valuables budget 0", map[string]any{"valuables_budget": 0}},
		{"workshop budget 0", map[string]any{"workshop_budget": 0}},
		{"stores per town 0", map[string]any{"stores_per_town": 0}},
		{"store spacing -1", map[string]any{"store_spacing": -1}},
		{"ads per hour 0", map[string]any{"ads_per_hour": 0}},
		{"ad gap under 1 s", map[string]any{"ad_region_gap_ms": 999}},
		{"commander 0", map[string]any{"commanders": []int{5, 0}}},
		{"commander past int32", map[string]any{"commanders": []int64{1 << 31}}},
		{"servitor lines not a bool", map[string]any{"servitor_lines": "yes"}},
		{"one bad of two", map[string]any{"max_online": 2, "ads_per_hour": 0}},
		{"xp cutoff the server does not name", map[string]any{"party_xp_cutoff": "bogus"}},
		{"xp cutoff not a string", map[string]any{"party_xp_cutoff": 20}},
		{"weights of an unknown preset", map[string]any{"party_weights": "wizard=1"}},
		{"weights not a string", map[string]any{"party_weights": 1}},
		{"brains of an unknown preset", map[string]any{"preset_brains": "wizard=new"}},
		{"an unknown brain", map[string]any{"preset_brains": "hunter=old"}},
		{"kill falloff gap -1", map[string]any{"kill_falloff_gap": -1}},
		{"kill falloff factor 0", map[string]any{"kill_falloff_factor": 0}},
		{"kill falloff factor over 1", map[string]any{"kill_falloff_factor": 1.5}},
		{"kill falloff factor not a number", map[string]any{"kill_falloff_factor": "5/6"}},
		{"demand weight over 100", map[string]any{"demand_weight": 101}},
		{"demand hold 0", map[string]any{"demand_hold": 0}},
		{"demand cooldown -1", map[string]any{"demand_cooldown": -1}},
		{"demand parties over 100", map[string]any{"demand_parties": 101}},
		{"demand margin -1", map[string]any{"demand_margin": -1}},
		{"drop rate items -1", map[string]any{"drop_rate_items": -1}},
		{"drop rate spoil over the top", map[string]any{"drop_rate_spoil": 1e6 + 1}},
		{"drop rate currency not a number", map[string]any{"drop_rate_currency": "1000"}},
		{"recipe drive -1", map[string]any{"recipe_drive": -1}},
		{"recipe drive over 1000", map[string]any{"recipe_drive": 1001}},
	}
	for _, tt := range refused {
		g.want(http.StatusBadRequest, "POST", "/api/settings", tt.body)
	}
	g.mu.Lock()
	n := len(g.applied)
	g.mu.Unlock()
	if n != 0 {
		t.Fatalf("%d applies after refusals, want none", n)
	}

	body := map[string]any{
		"commanders": []int{268435999, 268435001}, "gm_min_level": 5, "max_online": 2, "servitor_lines": true,
		"store_budget": 7, "valuables_budget": 8, "workshop_budget": 9, "stores_per_town": 1, "store_spacing": 0,
		"ads_per_hour": 4, "ad_region_gap_ms": 1000, "party_band": 4, "party_max_spread": 25,
		"party_xp_cutoff": "None", "party_weights": "Workshop=2, farmer=1",
		"preset_brains":    "Town=present, hunter=new",
		"kill_falloff_gap": 0, "kill_falloff_factor": 1,
		"demand_weight": 0.5, "demand_hold": 30, "demand_cooldown": 0, "demand_keep": 30, "demand_parties": 1, "demand_margin": 50, "recipe_drive": 6,
		"drop_rate_items": 100, "drop_rate_spoil": 0, "drop_rate_currency": 2.5,
	}
	got = settingsOf(t, g.want(http.StatusOK, "POST", "/api/settings", body))
	for name, s := range got {
		if s.Source != sourcePanel {
			t.Fatalf("%s source %q after its save, want panel", name, s.Source)
		}
	}
	if ids, _ := got["commanders"].Value.([]any); len(ids) != 2 || ids[0] != float64(268435001) {
		t.Fatalf("commanders %v, want both, sorted", got["commanders"].Value)
	}
	if got["party_xp_cutoff"].Value != "none" {
		t.Fatalf("saved party_xp_cutoff %v, want none", got["party_xp_cutoff"].Value)
	}
	if got["party_weights"].Value != "farmer=1 workshop=2" {
		t.Fatalf("saved party_weights %v, want farmer=1 workshop=2", got["party_weights"].Value)
	}
	if got["preset_brains"].Value != "hunter=new town=present" {
		t.Fatalf("saved preset_brains %v, want hunter=new town=present", got["preset_brains"].Value)
	}
	if got["kill_falloff_gap"].Value != float64(0) || got["kill_falloff_factor"].Value != float64(1) {
		t.Fatalf("saved kill_falloff_gap %v kill_falloff_factor %v, want 0 and 1", got["kill_falloff_gap"].Value, got["kill_falloff_factor"].Value)
	}
	if got["demand_weight"].Value != 0.5 || got["demand_hold"].Value != float64(30) || got["demand_cooldown"].Value != float64(0) {
		t.Fatalf("saved demand_weight %v demand_hold %v demand_cooldown %v, want 0.5, 30 and 0", got["demand_weight"].Value, got["demand_hold"].Value, got["demand_cooldown"].Value)
	}
	if got["drop_rate_items"].Value != float64(100) || got["drop_rate_spoil"].Value != float64(0) || got["drop_rate_currency"].Value != 2.5 {
		t.Fatalf("saved drop rates %v %v %v, want 100, 0 and 2.5", got["drop_rate_items"].Value, got["drop_rate_spoil"].Value, got["drop_rate_currency"].Value)
	}
	if got["store_spacing"].Value != float64(0) || got["servitor_lines"].Value != true {
		t.Fatalf("saved store_spacing %v servitor_lines %v", got["store_spacing"].Value, got["servitor_lines"].Value)
	}
	g.mu.Lock()
	applied := slices.Clone(g.applied)
	g.mu.Unlock()
	if len(applied) != 1 || *applied[0].AdsPerHour != 4 || *applied[0].StoresPerTown != 1 {
		t.Fatalf("applied %+v, want one apply of the change", applied)
	}
	var d dashboardView
	if err := json.Unmarshal([]byte(g.want(http.StatusOK, "GET", "/api/dashboard", nil)), &d); err != nil {
		t.Fatal(err)
	}
	if d.MaxOnline != 2 {
		t.Fatalf("dashboard max online %d, want the saved 2", d.MaxOnline)
	}
	if logs := g.stderr.String(); !strings.Contains(logs, `msg="setting changed" setting=max_online old=3 new=2`) {
		t.Fatalf("logs %q, want the change at Info", logs)
	}

	// Another save changes only what it sets.
	got = settingsOf(t, g.want(http.StatusOK, "POST", "/api/settings", map[string]any{"max_online": 3}))
	if got["max_online"].Value != float64(3) || got["max_online"].Source != sourcePanel || got["ads_per_hour"].Value != float64(4) {
		t.Fatalf("after a second save: max_online %+v ads_per_hour %+v", got["max_online"], got["ads_per_hour"])
	}
	g.stop()
	saved := g.reg.Settings()
	if *saved.MaxOnline != 3 || *saved.AdRegionGapMS != 1000 || !slices.Equal(*saved.Commanders, []int32{268435001, 268435999}) {
		t.Fatalf("registry kept %+v", saved)
	}
}
