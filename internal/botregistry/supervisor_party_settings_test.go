package botregistry

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// policy reads the party policy the supervisor's pass runs on, on the
// supervisor goroutine.
func (h *harness) policy(t *testing.T) botparty.Policy {
	t.Helper()
	var p botparty.Policy
	if err := h.sup.do(t.Context(), func() { p = *h.sup.cfg.Party }); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestSupervisorPartySettings: party_band and party_max_spread out of their
// bounds, or a band over the spread in effect, are refused with nothing
// saved or applied; a raised max spread lets an auto party of a spread of 6
// form and stay; lowered again, the next pass breaks it as level spread
// (#1006).
func TestSupervisorPartySettings(t *testing.T) {
	h, runs, f := partyRig(t, farmerBot("Farm"), supportBot("Heal"))
	ctx := t.Context()
	f["hz1"].set(func(s *botclient.Status) { s.Level = 26 })
	if _, err := h.sup.FormParty(ctx, "hz1", []string{"hz2"}, false); !errors.Is(err, ErrPartyRefused) || !strings.Contains(err.Error(), "spread") {
		t.Fatalf("an auto party at a spread of 6 on the default policy: %v", err)
	}

	for _, patch := range []Settings{
		{PartyBand: to[int64](-1)},
		{PartyMaxSpread: to[int64](botparty.SpreadLimit + 1)},
		{PartyBand: to[int64](6), PartyMaxSpread: to[int64](5)},
		{PartyBand: to[int64](6)},
		{PartyMaxSpread: to[int64](2)},
	} {
		if err := h.sup.SetSettings(ctx, patch); !errors.Is(err, ErrSetting) {
			t.Errorf("SetSettings(band %v spread %v) = %v, want ErrSetting", patch.PartyBand, patch.PartyMaxSpread, err)
		}
	}
	if p := h.policy(t); p.Band != 3 || p.MaxSpread != 5 {
		t.Fatalf("policy band %d spread %d after refusals, want 3 and 5", p.Band, p.MaxSpread)
	}
	if got := h.reg.Settings(); !reflect.DeepEqual(got, Settings{}) {
		t.Fatalf("refused settings kept: %+v", got)
	}

	if err := h.sup.SetSettings(ctx, Settings{PartyMaxSpread: to[int64](6)}); err != nil {
		t.Fatal(err)
	}
	if p := h.policy(t); p.Band != 3 || p.MaxSpread != 6 {
		t.Fatalf("policy band %d spread %d, want 3 and 6", p.Band, p.MaxSpread)
	}
	if _, err := h.sup.FormParty(ctx, "hz1", []string{"hz2"}, false); err != nil {
		t.Fatalf("an auto party at a spread of 6 under a max spread of 6: %v", err)
	}
	h.partyPass(t)
	wantHanded(t, "first pass", f["hz2"], "join Farm")
	f["hz2"].answer(nil, "join Farm")
	h.partyPass(t)
	wantHanded(t, "second pass", f["hz1"], "lead Heal")
	f["hz1"].answer(nil, "lead Heal")
	inParty(f["hz1"], f["hz2"])
	h.partyPass(t)
	wantHanded(t, "kept", f["hz1"], "lead Heal")

	// Lowered while it runs: the next pass breaks it, the leader first.
	if err := h.sup.SetSettings(ctx, Settings{PartyMaxSpread: to[int64](5)}); err != nil {
		t.Fatal(err)
	}
	h.partyPass(t)
	wantHanded(t, "spread", f["hz1"], "lead Heal", "unparty")
	if m := h.metrics.Collect(t0); !maps.Equal(m.PartiesBroken, map[string]uint64{botparty.WhySpread: 1}) {
		t.Errorf("broken %v, want one level spread", m.PartiesBroken)
	}
	if got := h.reg.Settings(); !reflect.DeepEqual(got, Settings{PartyMaxSpread: to[int64](5)}) {
		t.Errorf("kept %+v, want the max spread 5", got)
	}
	h.stop(t, runs...)
}

// TestSupervisorPartySpreadPolicy: New refuses a band and spread out of
// botparty.CheckSpread, and keeps its own copy of the policy.
func TestSupervisorPartySpreadPolicy(t *testing.T) {
	cfg := func(p *botparty.Policy) Config {
		return Config{Registry: &Registry{}, Run: func(ctx context.Context, r Run) error { return nil }, Gate: &botclient.LoginGate{}, Clock: newClock(), MaxOnline: 1, Party: p}
	}
	for _, bs := range [][2]int32{{-1, 5}, {6, 5}, {3, botparty.SpreadLimit + 1}} {
		p := botparty.DefaultPolicy()
		p.Band, p.MaxSpread = bs[0], bs[1]
		if _, err := New(cfg(&p)); err == nil {
			t.Errorf("band %d spread %d accepted", bs[0], bs[1])
		}
	}
	p := botparty.DefaultPolicy()
	p.MaxSpread = 25
	s, err := New(cfg(&p))
	if err != nil {
		t.Fatal(err)
	}
	p.MaxSpread = 7
	if s.cfg.Party.MaxSpread != 25 {
		t.Fatalf("supervisor's max spread %d after the caller's write, want its own 25", s.cfg.Party.MaxSpread)
	}
}

// TestPartySettingsPair: a band over the spread, both set, is refused on
// save and on load; one of the pair alone is in bounds.
func TestPartySettingsPair(t *testing.T) {
	tests := []struct {
		name string
		s    Settings
		ok   bool
	}{
		{"band 4 spread 25", Settings{PartyBand: to[int64](4), PartyMaxSpread: to[int64](25)}, true},
		{"band 0 spread 0", Settings{PartyBand: to[int64](0), PartyMaxSpread: to[int64](0)}, true},
		{"band 6 alone", Settings{PartyBand: to[int64](6)}, true},
		{"band 6 spread 5", Settings{PartyBand: to[int64](6), PartyMaxSpread: to[int64](5)}, false},
		{"band -1", Settings{PartyBand: to[int64](-1)}, false},
		{"spread -1", Settings{PartyMaxSpread: to[int64](-1)}, false},
		{"spread 81", Settings{PartyMaxSpread: to[int64](81)}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.s.Validate(); (err == nil) != tt.ok || (err != nil && !errors.Is(err, ErrSetting)) {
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

	dir := t.TempDir()
	content := `{"version": 2, "settings": {"party_band": 6, "party_max_spread": 5}, "prefixes": [], "bots": []}`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := Open(dir)
	if err == nil {
		_ = r.Close()
		t.Fatal("Open accepted party band 6 over max spread 5")
	}
	if !errors.Is(err, ErrSetting) || !strings.Contains(err.Error(), "band 6") {
		t.Fatalf("Open err = %v, want the pair named", err)
	}
}
