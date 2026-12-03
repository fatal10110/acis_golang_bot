package main

import (
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botparty"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestPartyFlags: -party-band and -party-max-spread parse on `bots ui` and
// `bots swarm`, default to the default policy's and reach the policy each
// runs; a pair out of botparty.CheckSpread is refused (#1006).
func TestPartyFlags(t *testing.T) {
	parsers := map[string]struct {
		base  []string
		parse func([]string) (partyOptions, error)
	}{
		"ui": {[]string{"-secret-file", "s"}, func(a []string) (partyOptions, error) {
			o, err := parseUIFlags(a, io.Discard)
			return o.party, err
		}},
		"swarm": {[]string{"-secret-file", "s", "-prefix", "hz", "-bots", "3"}, func(a []string) (partyOptions, error) {
			o, err := parseSwarmFlags(a, io.Discard)
			return o.party, err
		}},
	}
	tests := []struct {
		name         string
		args         []string
		band, spread int32
		wantErr      string
	}{
		{"defaults", nil, 3, 5, ""},
		{"wide", []string{"-party-band", "4", "-party-max-spread", "25"}, 4, 25, ""},
		{"limit", []string{"-party-band", "80", "-party-max-spread", "80"}, 80, 80, ""},
		{"band over spread", []string{"-party-band", "6"}, 0, 0, "-party-band 6"},
		{"negative band", []string{"-party-band", "-1"}, 0, 0, "want 0 or more"},
		{"spread past the limit", []string{"-party-max-spread", "81"}, 0, 0, "want at most 80"},
	}
	for cmd, p := range parsers {
		for _, tt := range tests {
			t.Run(cmd+" "+tt.name, func(t *testing.T) {
				o, err := p.parse(append(append([]string{}, p.base...), tt.args...))
				if tt.wantErr != "" {
					if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
						t.Fatalf("err = %v, want %q", err, tt.wantErr)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				want := botparty.DefaultPolicy()
				want.Band, want.MaxSpread = tt.band, tt.spread
				if got := o.policy(); !reflect.DeepEqual(got, want) {
					t.Fatalf("policy %+v, want %+v", got, want)
				}
			})
		}
	}
}

// TestUIPartySettings: the party flags seed their panel settings, and a
// saved value wins over them for the policy the start runs.
func TestUIPartySettings(t *testing.T) {
	o, err := parseUIFlags([]string{"-secret-file", "s", "-party-max-spread", "25"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !o.explicit["party-max-spread"] || o.explicit["party-band"] {
		t.Fatalf("explicit %v, want -party-max-spread alone", o.explicit)
	}
	s := o.flagSettings()
	if *s.PartyBand != 3 || *s.PartyMaxSpread != 25 {
		t.Fatalf("flag settings band %d spread %d, want 3 and 25", *s.PartyBand, *s.PartyMaxSpread)
	}
	o.useSettings(s.Merge(botregistry.Settings{PartyBand: new(int64(4)), PartyMaxSpread: new(int64(30))}))
	if p := o.party.policy(); p.Band != 4 || p.MaxSpread != 30 {
		t.Fatalf("policy band %d spread %d, want the saved 4 and 30", p.Band, p.MaxSpread)
	}
}

// TestUIStartPartyPair: a saved band with a given -party-max-spread that
// together break the pair refuses the start and names the saved settings.
func TestUIStartPartyPair(t *testing.T) {
	o, err := parseUIFlags([]string{"-secret-file", "s", "-party-max-spread", "5"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if err := o.checkStartParty(); err != nil {
		t.Fatalf("flags alone: %v", err)
	}
	o.useSettings(o.flagSettings().Merge(botregistry.Settings{PartyBand: new(int64(8))}))
	err = o.checkStartParty()
	if err == nil || !strings.Contains(err.Error(), "-party-band 8, -party-max-spread 5") || !strings.Contains(err.Error(), "saved settings") {
		t.Fatalf("err %v, want the pair and the saved settings named", err)
	}
}
