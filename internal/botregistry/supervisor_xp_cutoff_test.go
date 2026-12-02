package botregistry

import (
	"errors"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// TestSupervisorPartyXPCutoff: a party_xp_cutoff the server does not name
// is refused with nothing saved or applied; under the default level 20 an
// auto party of a spread of 21 is refused, under none it forms and stays,
// and back at level 20 the next pass breaks it as xp cutoff (#1007).
func TestSupervisorPartyXPCutoff(t *testing.T) {
	h, runs, f := partyRig(t, farmerBot("Farm"), supportBot("Heal"))
	ctx := t.Context()
	f["hz1"].set(func(s *botclient.Status) { s.Level = 31 })
	f["hz2"].set(func(s *botclient.Status) { s.Level = 10 })

	for _, x := range []string{"bogus", "level 81", "percentage", ""} {
		if err := h.sup.SetSettings(ctx, Settings{PartyXPCutoff: new(x)}); !errors.Is(err, ErrSetting) {
			t.Errorf("SetSettings(cutoff %q) = %v, want ErrSetting", x, err)
		}
	}
	if p := h.policy(t); p.XPCutoff != botparty.DefaultXPCutoff {
		t.Fatalf("policy cutoff %v after refusals, want level 20", p.XPCutoff)
	}
	if got := h.reg.Settings(); !reflect.DeepEqual(got, Settings{}) {
		t.Fatalf("refused settings kept: %+v", got)
	}

	if err := h.sup.SetSettings(ctx, Settings{PartyMaxSpread: to[int64](30)}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sup.FormParty(ctx, "hz1", []string{"hz2"}, false); !errors.Is(err, ErrPartyRefused) || !strings.Contains(err.Error(), "xp cutoff level 20") {
		t.Fatalf("an auto party at a spread of 21 under the cutoff level 20: %v", err)
	}
	if err := h.sup.SetSettings(ctx, Settings{PartyXPCutoff: new("None")}); err != nil {
		t.Fatal(err)
	}
	if p := h.policy(t); p.XPCutoff != (botparty.XPCutoff{Method: botparty.CutoffNone}) {
		t.Fatalf("policy cutoff %v, want none", p.XPCutoff)
	}
	if _, err := h.sup.FormParty(ctx, "hz1", []string{"hz2"}, false); err != nil {
		t.Fatalf("an auto party at a spread of 21 under the cutoff none: %v", err)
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

	if err := h.sup.SetSettings(ctx, Settings{PartyXPCutoff: new("level 20")}); err != nil {
		t.Fatal(err)
	}
	h.partyPass(t)
	wantHanded(t, "cutoff", f["hz1"], "lead Heal", "unparty")
	if m := h.metrics.Collect(t0); !maps.Equal(m.PartiesBroken, map[string]uint64{botparty.WhyCutoff: 1}) {
		t.Errorf("broken %v, want one xp cutoff", m.PartiesBroken)
	}
	want := Settings{PartyMaxSpread: to[int64](30), PartyXPCutoff: new("level 20")}
	if got := h.reg.Settings(); !reflect.DeepEqual(got, want) {
		t.Errorf("kept %+v, want the max spread 30 and the cutoff level 20", got)
	}
	h.stop(t, runs...)
}

// TestPartyXPCutoffSetting: the setting's value is its text form, which a
// merge writes in ParseXPCutoff's one form; the panel lists it after the
// party max spread.
func TestPartyXPCutoffSetting(t *testing.T) {
	s := Settings{}.Merge(Settings{PartyXPCutoff: new(" Percentage  3.0 ")})
	if got := settingNamed(t, "party_xp_cutoff").Value(s); got != "percentage 3" {
		t.Fatalf("value %v, want percentage 3", got)
	}
	if got := settingNamed(t, "party_xp_cutoff").Value(Settings{}); got != nil {
		t.Fatalf("unset value %v, want nil", got)
	}
	names := make([]string, 0, len(settingList))
	for _, st := range SettingList() {
		names = append(names, st.Name)
	}
	if i := strings.Index(strings.Join(names, ","), "party_max_spread,party_xp_cutoff"); i < 0 {
		t.Fatalf("settings %v, want party_xp_cutoff after party_max_spread", names)
	}
}

// settingNamed is the Setting of name.
func settingNamed(t *testing.T, name string) Setting {
	t.Helper()
	for _, st := range SettingList() {
		if st.Name == name {
			return st
		}
	}
	t.Fatalf("no setting %s", name)
	return Setting{}
}
