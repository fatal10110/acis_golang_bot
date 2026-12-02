package main

import (
	"io"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botparty"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestPartyXPCutoffFlag: -party-xp-cutoff parses on `bots ui` and `bots
// swarm`, defaults to the server's level 20 and reaches the policy each
// runs; a method the server does not name or a number out of bounds is
// refused (#1007).
func TestPartyXPCutoffFlag(t *testing.T) {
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
		name    string
		args    []string
		want    botparty.XPCutoff
		wantErr string
	}{
		{"default", nil, botparty.DefaultXPCutoff, ""},
		{"none", []string{"-party-xp-cutoff", "none"}, botparty.XPCutoff{Method: botparty.CutoffNone}, ""},
		{"auto", []string{"-party-xp-cutoff", "auto"}, botparty.XPCutoff{Method: botparty.CutoffAuto}, ""},
		{"level", []string{"-party-xp-cutoff", "level 30"}, botparty.XPCutoff{Method: botparty.CutoffLevel, Level: 30}, ""},
		{"percentage", []string{"-party-xp-cutoff", "percentage 3"}, botparty.XPCutoff{Method: botparty.CutoffPercentage, Percent: 3}, ""},
		{"unknown method", []string{"-party-xp-cutoff", "bogus"}, botparty.XPCutoff{}, "-party-xp-cutoff"},
		{"level past the limit", []string{"-party-xp-cutoff", "level 81"}, botparty.XPCutoff{}, "0 to 80"},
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
				if got := o.policy().XPCutoff; got != tt.want {
					t.Fatalf("cutoff %+v, want %+v", got, tt.want)
				}
			})
		}
	}
}

// TestUIPartyXPCutoffSetting: -party-xp-cutoff seeds its panel setting, and
// a saved value wins over it for the policy the start runs.
func TestUIPartyXPCutoffSetting(t *testing.T) {
	o, err := parseUIFlags([]string{"-secret-file", "s", "-party-xp-cutoff", "auto"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !o.explicit["party-xp-cutoff"] {
		t.Fatalf("explicit %v, want -party-xp-cutoff", o.explicit)
	}
	s := o.flagSettings()
	if *s.PartyXPCutoff != "auto" {
		t.Fatalf("flag setting %q, want auto", *s.PartyXPCutoff)
	}
	o.useSettings(s.Merge(botregistry.Settings{PartyXPCutoff: new("none")}))
	if err := o.checkStartParty(); err != nil {
		t.Fatal(err)
	}
	if got := o.party.policy().XPCutoff; got != (botparty.XPCutoff{Method: botparty.CutoffNone}) {
		t.Fatalf("policy cutoff %+v, want the saved none", got)
	}
}
